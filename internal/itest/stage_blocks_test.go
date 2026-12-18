//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// blocchiEnv è l'ambiente delle richieste (newOndataEnv) con in più un richiedente del portale.
type blocchiEnv struct {
	*ondataEnv
	req *user
}

func newBlocchiEnv(t *testing.T, prefix string) *blocchiEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Blocchi " + prefix, AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, finance.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"dm":      {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"pmo":     {Roles: []string{"editor"}, Groups: []string{"PMO"}},
		"sponsor": {Roles: []string{"viewer"}},
		"fin":     {Roles: []string{"editor", "finance"}},
		"cur":     {Roles: []string{"editor"}},
		"req":     {MemberType: "requester", Roles: []string{"requester"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	l := func(n string) *user { return login(t, srv.URL, n+"@"+slug+".test", testPassword) }
	return &blocchiEnv{ondataEnv: &ondataEnv{t: t, d: d, tenantID: ten.TenantID, ap: ap,
		admin: l("admin"), dm: l("dm"), pmo: l("pmo"), sponsor: l("sponsor"), fin: l("fin"), cur: l("cur")}, req: l("req")}
}

// approved porta una richiesta in Pianificazione: stima, budget approvato, approvazione di sponsor e PMO.
func (e *blocchiEnv) approved(title string) (key, id string) {
	e.t.Helper()
	key, id = e.request(title, 4_000_000)
	budgetApprovato(e.t, id)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	e.approveAll(key)
	if s := state(e.t, e.dm, key); s != "Pianificazione" {
		e.t.Fatalf("richiesta dopo l'approvazione: %q", s)
	}
	return key, id
}

func params(m map[string]any) map[string]any {
	p, _ := m["params"].(map[string]any)
	return p
}

// Blocchi per fase dei dati della richiesta (processo di partenza): dall'Approvazione in poi stima,
// obbligo, scadenza normativa, driver e unità sono bloccati per tutti (l'amministratore li cambia d'ufficio); il
// rifiuto dice perché e che cosa fare. Dopo «Correggi la fase» in Prioritizzazione si cambiano di nuovo,
// e la richiesta ripassa dall'approvazione. I ruoli restano modificabili.
func TestBlocchiFaseDatiDellaRichiesta(t *testing.T) {
	e := newBlocchiEnv(t, "blocchidati")
	key, id := e.approved("Firma digitale")
	patch := func(u *user, body map[string]any, want int) map[string]any {
		return u.do("PATCH", "/api/v1/demand/requests/"+id, body, want)
	}

	// Il blocco, con il motivo e il rimedio.
	got := patch(e.dm, map[string]any{"estimate_high_cents": 9_000_000, "reason": "più integrazioni"}, http.StatusUnprocessableEntity)
	p := params(got)
	if got["code"] != "validation.field_locked" || got["field"] != "estimate_max" || p["remedy"] != "correct_phase" ||
		p["until"] != "Prioritizzazione" || p["phase"] != "Pianificazione" || p["key"] != key || p["field"] != "Stima massima" {
		t.Fatalf("stima dopo l'approvazione: %v", got)
	}
	if d, _ := got["detail"].(string); !strings.Contains(d, "Correggi la fase") || !strings.Contains(d, "Prioritizzazione") {
		t.Fatalf("il messaggio non dice che cosa fare: %q", d)
	}
	// Chi non amministra resta fermo anche sugli altri dati; l'amministratore li cambia d'ufficio
	// (engine/by_admin.go): la storia lo dice, una volta per dato.
	if got := patch(e.dm, map[string]any{"driver": "risk"}, http.StatusUnprocessableEntity); got["code"] != "validation.field_locked" || got["field"] != "driver" {
		t.Fatalf("driver cambiato dal demand manager: %v", got)
	}
	patch(e.admin, map[string]any{"driver": "risk"}, http.StatusNoContent)
	patch(e.admin, map[string]any{"driver": "efficiency"}, http.StatusNoContent)
	byAdmin := 0
	for _, a := range e.dm.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)["items"].([]any) {
		if m := a.(map[string]any); m["kind"] == "by_admin" && m["field_key"] == "field.locked.driver" {
			byAdmin++
		}
	}
	if byAdmin != 1 {
		t.Fatalf("driver cambiato d'ufficio: %d voci nella storia, attesa una", byAdmin)
	}
	// Lo stesso valore non è una modifica; la data desiderata non è bloccata.
	patch(e.dm, map[string]any{"estimate_high_cents": 4_000_000, "desired_date": "2027-05-01"}, http.StatusNoContent)

	// La scheda mostra i dati bloccati.
	locks := e.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["demand"].(map[string]any)["locks"].(map[string]any)
	if _, ok := locks["estimate_max"]; !ok || locks["desired_date"] != nil || len(locks) != 6 {
		t.Fatalf("blocchi nella scheda: %v", locks)
	}

	// I ruoli restano modificabili.
	e.dm.do("PUT", "/api/v1/elements/"+key+"/stakeholders/sponsor", map[string]any{"reason": "prova", "member_id": e.cur.member}, http.StatusOK)

	// «Correggi la fase»: torna in Prioritizzazione, la stima si cambia, la richiesta ripassa dall'approvazione.
	e.admin.do("POST", "/api/v1/elements/"+key+"/correct-phase", map[string]any{"to": "Prioritizzazione", "reason": "stima da rifare"}, http.StatusOK)
	patch(e.dm, map[string]any{"estimate_high_cents": 9_000_000, "reason": "più integrazioni"}, http.StatusNoContent)
	if l := e.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["demand"].(map[string]any)["locks"].(map[string]any); len(l) != 0 {
		t.Fatalf("blocchi dopo la correzione: %v", l)
	}
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	if n := len(e.approvals(e.sponsor, key)); n < 2 {
		t.Fatalf("la richiesta non ripassa dall'approvazione: %d richieste", n)
	}
	// In Approvazione è di nuovo bloccata.
	patch(e.dm, map[string]any{"estimate_low_cents": 1_000_000}, http.StatusUnprocessableEntity)

	if n := auditCount(t, e.ondataEnv, "element.correct_phase"); n != 1 {
		t.Fatalf("correzione nel registro: %d", n)
	}
}

// Il richiedente modifica la richiesta in Bozza; dopo l'invio non più, finché non gli viene rimandata.
func TestBlocchiFaseRichiedente(t *testing.T) {
	e := newBlocchiEnv(t, "blocchireq")
	r := e.req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Badge per i visitatori"}, http.StatusCreated)
	id := r["id"].(string)
	title := func(u *user, s string, want int) map[string]any {
		v := u.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)["version"]
		return u.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": v, "title": s}, want)
	}
	title(e.req, "Badge per gli ospiti", http.StatusOK)
	e.req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	if got := title(e.req, "Badge per tutti", http.StatusUnprocessableEntity); got["code"] != "validation.field_locked_requester" || params(got)["until"] != "Bozza" {
		t.Fatalf("modifica del richiedente dopo l'invio: %v", got)
	}
	// Il demand manager la modifica ancora; rimandata in bozza, il richiedente di nuovo.
	title(e.dm, "Badge per gli ospiti esterni", http.StatusOK)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Bozza", "comment": "manca il numero di badge"}, http.StatusOK)
	title(e.req, "Badge per 40 ospiti", http.StatusOK)
}

// Campi personalizzati: «modificabile fino a» dalla pagina dei campi; dopo la fase il campo è bloccato
// per tutti, la scheda lo mostra bloccato con il motivo, «Correggi la fase» lo sblocca.
func TestBlocchiFaseCampoPersonalizzato(t *testing.T) {
	e := newBlocchiEnv(t, "blocchicampo")
	e.admin.do("POST", "/api/v1/fields", map[string]any{"key": "fornitore_preferito", "name": "Fornitore preferito", "data_type": "string"}, http.StatusCreated)
	// Una fase che non è nel percorso si rifiuta.
	e.admin.do("PUT", "/api/v1/fields/fornitore_preferito/types/business_request", map[string]any{"editable_until": "Inesistente"}, http.StatusUnprocessableEntity)
	e.admin.do("PUT", "/api/v1/fields/fornitore_preferito/types/business_request", map[string]any{"editable_until": "valutazione"}, http.StatusOK)
	// Una modifica dell'associazione senza editable_until lo lascia com'è.
	f := e.admin.do("PUT", "/api/v1/fields/fornitore_preferito/types/business_request", map[string]any{"section": "Acquisti"}, http.StatusOK)
	if f["types"].([]any)[0].(map[string]any)["editable_until"] != "Valutazione" {
		t.Fatalf("associazione: %v", f["types"])
	}
	key, id := e.request("Rinnovo stampanti", 2_000_000) // in Prioritizzazione: oltre Valutazione
	diagnoseField := func(u *user, allowed bool) {
		t.Helper()
		x := accessOn(t, e.admin, id, u)
		for _, f := range cList(x["fields"]) {
			if row := cObj(f); row["key"] == "fornitore_preferito" && cObj(row["write"])["allowed"] == allowed {
				return
			}
		}
		t.Fatalf("campo fornitore: %v", x)
	}
	diagnoseField(e.dm, false)
	diagnoseField(e.admin, true)
	version := func() any {
		return e.admin.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)["version"]
	}
	got := e.dm.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": version(), "fields": map[string]any{"fornitore_preferito": "Acme"}}, http.StatusUnprocessableEntity)
	if got["code"] != "validation.field_locked" || got["field"] != "fornitore_preferito" || params(got)["until"] != "Valutazione" {
		t.Fatalf("campo bloccato: %v", got)
	}
	var locked map[string]any
	for _, c := range e.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["custom_fields"].([]any) {
		if m := c.(map[string]any); m["key"] == "fornitore_preferito" {
			locked, _ = m["locked"].(map[string]any)
		}
	}
	if locked == nil || locked["until"] != "Valutazione" || locked["phase"] != "Prioritizzazione" {
		t.Fatalf("campo bloccato nella scheda: %v", locked)
	}
	el := e.dm.do("GET", "/api/v1/elements/"+key+"/locks", nil, http.StatusOK)
	if _, ok := el["locks"].(map[string]any)["fornitore_preferito"]; !ok {
		t.Fatalf("blocchi dell'elemento: %v", el)
	}
	// Il demand manager (responsabile della richiesta) la riporta in Valutazione e il campo si modifica.
	e.dm.do("POST", "/api/v1/elements/"+key+"/correct-phase", map[string]any{"to": "Valutazione", "reason": "fornitore da indicare"}, http.StatusOK)
	diagnoseField(e.dm, true)
	e.admin.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": version(), "fields": map[string]any{"fornitore_preferito": "Acme"}}, http.StatusOK)

	// Dalla configurazione del tipo: chi non configura processi né campi non la cambia.
	e.cur.do("PUT", "/api/v1/types/business_request/locks/fornitore_preferito", map[string]any{"until": ""}, http.StatusForbidden)
	tl := e.admin.do("PUT", "/api/v1/types/business_request/locks/fornitore_preferito", map[string]any{"until": ""}, http.StatusOK)
	for _, it := range tl["items"].([]any) {
		if m := it.(map[string]any); m["key"] == "fornitore_preferito" && m["until"] != "" {
			t.Fatalf("blocco tolto: %v", m)
		}
	}
	if n := auditCount(t, e.ondataEnv, "field.lock"); n != 1 {
		t.Fatalf("registro dei blocchi: %d", n)
	}
}

// Un'organizzazione che esisteva prima dei blocchi non ne ha finché chi amministra il processo non
// accetta la proposta; scartarla la toglie; un dato si blocca anche a mano.
func TestBlocchiFaseOrganizzazioneEsistente(t *testing.T) {
	e := newBlocchiEnv(t, "blocchiesist")
	// Come fa la migrazione 0181 per le organizzazioni esistenti.
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `insert into type_lock_settings (tenant_id, type_id, mode)
			select app_tenant(), id, 'proposed' from element_types where key = 'business_request'`)
		return err
	})
	key, id := e.approved("Archivio ottico")
	e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"driver": "risk"}, http.StatusNoContent)

	// La proposta la vede chi amministra il processo, non chi lavora la richiesta.
	if pr := e.dm.do("GET", "/api/v1/elements/"+key+"/locks", nil, http.StatusOK)["proposal"].([]any); len(pr) != 0 {
		t.Fatalf("proposta al demand manager: %v", pr)
	}
	pr := e.admin.do("GET", "/api/v1/elements/"+key+"/locks", nil, http.StatusOK)["proposal"].([]any)
	if len(pr) != 7 {
		t.Fatalf("proposta all'amministratore: %v", pr)
	}
	tl := e.admin.do("GET", "/api/v1/types/business_request/locks", nil, http.StatusOK)
	if tl["mode"] != "proposed" || len(tl["proposal"].([]any)) != 7 || tl["can_edit"] != true {
		t.Fatalf("configurazione dei blocchi: %v", tl)
	}
	e.cur.do("POST", "/api/v1/types/business_request/locks/proposal", map[string]any{"accept": true}, http.StatusForbidden)

	// Accettata: i blocchi entrano in vigore.
	tl = e.admin.do("POST", "/api/v1/types/business_request/locks/proposal", map[string]any{"accept": true}, http.StatusOK)
	if tl["mode"] != "configured" || len(tl["proposal"].([]any)) != 0 {
		t.Fatalf("dopo l'accettazione: %v", tl)
	}
	e.admin.do("POST", "/api/v1/types/business_request/locks/proposal", map[string]any{"accept": true}, http.StatusUnprocessableEntity)
	if got := e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"driver": "efficiency"}, http.StatusUnprocessableEntity); got["code"] != "validation.field_locked" {
		t.Fatalf("driver dopo l'accettazione: %v", got)
	}
	// A mano: la data desiderata si blocca da Valutazione, l'unità torna libera.
	e.admin.do("PUT", "/api/v1/types/business_request/locks/desired_date", map[string]any{"until": "Valutazione"}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/types/business_request/locks/driver", map[string]any{"until": ""}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/types/business_request/locks/inesistente", map[string]any{"until": "Valutazione"}, http.StatusUnprocessableEntity)
	e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"desired_date": "2027-09-01"}, http.StatusUnprocessableEntity)
	e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"driver": "efficiency"}, http.StatusNoContent)

	// Un'altra organizzazione scarta la proposta: niente blocchi, niente proposta.
	o := newBlocchiEnv(t, "blocchiscarta")
	o.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `insert into type_lock_settings (tenant_id, type_id, mode)
			select app_tenant(), id, 'proposed' from element_types where key = 'business_request'`)
		return err
	})
	tl = o.admin.do("POST", "/api/v1/types/business_request/locks/proposal", map[string]any{"accept": false}, http.StatusOK)
	if tl["mode"] != "dismissed" || len(tl["proposal"].([]any)) != 0 {
		t.Fatalf("proposta scartata: %v", tl)
	}
	_, oid := o.approved("Portale fornitori")
	o.dm.do("PATCH", "/api/v1/demand/requests/"+oid, map[string]any{"estimate_high_cents": 3_000_000, "reason": "sconto"}, http.StatusNoContent)
	if n := auditCount(t, o.ondataEnv, "field.lock_proposal"); n != 1 {
		t.Fatalf("registro della proposta: %d", n)
	}
}

// auditCount conta gli eventi del registro dell'organizzazione con quell'azione.
func auditCount(t *testing.T, e *ondataEnv, action string) int {
	t.Helper()
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2`, e.tenantID, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
