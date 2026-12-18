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
	"regia/internal/modules/architecture"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/demand"
	"regia/internal/modules/governance"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Modelli di change standard e CAB (primo tempo: le parti che non hanno bisogno del tipo change).

type cabEnv struct {
	t                        *testing.T
	slug, tenantID           string
	srv                      *httptest.Server
	admin, pres, seg, autore *user
	bodyID                   string
}

func newCABEnv(t *testing.T, prefix string) *cabEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "CAB " + prefix, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rk := risk.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Risk: rk,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &cabEnv{t: t, slug: slug, tenantID: ten.TenantID, srv: srv}
	add := func(name string, in tenant.MemberInput) *user {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
		return login(t, srv.URL, in.Email, testPassword)
	}
	e.admin = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	e.pres = add("presidente", tenant.MemberInput{Roles: []string{"editor"}})
	e.seg = add("segretario", tenant.MemberInput{Roles: []string{"viewer"}})
	e.autore = add("autore", tenant.MemberInput{Roles: []string{"editor"}})
	body := e.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": "CAB", "kind": "cab", "chair_id": e.pres.member, "secretary_id": e.seg.member,
		"quorum": 1, "auto_agenda": true, "sample_size": 2, "members": []any{map[string]any{"member_id": e.seg.member, "voting": false}}}, http.StatusCreated)
	e.bodyID = body["id"].(string)
	if body["auto_agenda"] != true || body["sample_size"] != float64(2) || body["kind_name"] != "Change advisory board" {
		t.Fatalf("organo: %v", body)
	}
	return e
}

func (e *cabEnv) tx(fn func(ctx context.Context, tx pgx.Tx) error) {
	e.t.Helper()
	if err := testDB.InTenant(context.Background(), e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return fn(context.Background(), tx) }); err != nil {
		e.t.Fatal(err)
	}
}

func (e *cabEnv) sql(q string, args ...any) {
	e.t.Helper()
	if _, err := testDB.Owner.Exec(context.Background(), q, args...); err != nil {
		e.t.Fatal(err)
	}
}

// meeting pianifica una seduta del CAB fra qualche giorno.
func (e *cabEnv) meeting(days int) string {
	at := time.Now().Add(time.Duration(days) * 24 * time.Hour).UTC().Format(time.RFC3339)
	m := e.pres.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": e.bodyID, "scheduled_at": at}, http.StatusCreated)
	return m["id"].(string)
}

// hold porta la seduta a «svolta» con il presidente presente.
func (e *cabEnv) hold(mid string) {
	e.pres.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "held"}, http.StatusOK)
	e.pres.do("PUT", "/api/v1/governance/meetings/"+mid+"/attendance", map[string]any{"attendance": []any{map[string]any{"member_id": e.pres.member, "present": true}}}, http.StatusOK)
}

func items(m map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	l, _ := m["items"].([]any)
	for _, it := range l {
		x := it.(map[string]any)
		out[x["key"].(string)] = x
	}
	return out
}

// Un modello di change standard: si scrive in bozza, il CAB lo approva in seduta (chi lo ha proposto no),
// poi Check dice se un change lo rispetta, con il perché; scadenza e revoca lo sospendono.
func TestModelloStandardCicloECheck(t *testing.T) {
	e := newCABEnv(t, "mcs")
	// Prima del primo uso il tipo non c'è: nasce lazy.
	list := e.admin.do("GET", "/api/v1/change-models", nil, http.StatusOK)
	if l, _ := list["items"].([]any); len(l) != 0 {
		t.Fatalf("elenco iniziale: %v", list)
	}
	// Una condizione non valida o con un fatto sconosciuto (il tipo change non c'è: solo la sintassi).
	e.autore.do("POST", "/api/v1/change-models", map[string]any{"title": "Storto", "condition": "tipo_intervento: >"}, http.StatusUnprocessableEntity)
	m1 := e.pres.do("POST", "/api/v1/change-models", map[string]any{"title": "Correttivo minore", "description": "Correzioni senza impatto sui dati",
		"condition": "tipo_intervento: Minor -application.criticality: critical", "valid_until": "2099-12-31", "sample_rate": 10,
		"window": map[string]any{"days": []int{1, 2, 3, 4, 5}, "from": "08:00", "to": "18:00", "timezone": "Europe/Rome"}}, http.StatusCreated)
	if m1["key"] != "MCS-1" || m1["state"] != "Bozza" || m1["editable"] != true || m1["active"] != false {
		t.Fatalf("modello creato: %v", m1)
	}
	if !strings.Contains(m1["why"].(string), "non è approvato") {
		t.Fatalf("perché non vale: %v", m1["why"])
	}
	// Anteprima: «oggi vera per N su M» sugli elementi del tipo indicato (qui le richieste: nessuna).
	pv := e.admin.do("POST", "/api/v1/change-models/preview", map[string]any{"condition": "state: Bozza", "type": "business_request"}, http.StatusOK)
	if pv["ok"] != true || pv["total"] != float64(0) || pv["matched"] != float64(0) {
		t.Fatalf("anteprima: %v", pv)
	}
	if bad := e.admin.do("POST", "/api/v1/change-models/preview", map[string]any{"condition": "senza due punti", "type": "business_request"}, http.StatusOK); bad["ok"] != false || bad["error"] == nil {
		t.Fatalf("anteprima di una condizione non valida: %v", bad)
	}

	// La seduta c'è già: la richiesta di approvazione si iscrive da sola, come punto proposto.
	mid := e.meeting(7)
	e.pres.do("POST", "/api/v1/elements/"+m1["id"].(string)+"/transitions", map[string]any{"to": "In approvazione"}, http.StatusOK)
	mt := e.pres.do("GET", "/api/v1/governance/meetings/"+mid, nil, http.StatusOK)
	it := items(mt)["MCS-1"]
	if it == nil || it["proposed"] != true || it["purpose"] != "decision" || it["type"] != "change_model" {
		t.Fatalf("punto iscritto da solo: %v", mt["items"])
	}
	// In approvazione la definizione non si cambia.
	e.autore.do("PATCH", "/api/v1/change-models/MCS-1", map[string]any{"sample_rate": 20}, http.StatusUnprocessableEntity)
	// Ricomporre non duplica niente.
	e.pres.do("POST", "/api/v1/governance/meetings/"+mid+"/compose", nil, http.StatusOK)
	mt = e.pres.do("POST", "/api/v1/governance/meetings/"+mid+"/compose", nil, http.StatusOK)
	if len(mt["items"].([]any)) != 1 {
		t.Fatalf("la ricomposizione ha duplicato: %v", mt["items"])
	}
	e.hold(mid)
	// Quattro occhi: chi ha proposto il modello (qui il presidente) non lo approva.
	e.pres.do("POST", "/api/v1/governance/meetings/"+mid+"/items/MCS-1/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	// Lo approva il segretario del CAB, che decide al posto di chi presiede.
	e.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/items/MCS-1/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	got := e.admin.do("GET", "/api/v1/change-models/MCS-1", nil, http.StatusOK)
	if got["state"] != "Approvato" || got["active"] != true || got["why"] != "" {
		t.Fatalf("modello approvato: %v", got)
	}
	// Approvato non si modifica più.
	e.autore.do("PATCH", "/api/v1/change-models/MCS-1", map[string]any{"sample_rate": 20}, http.StatusUnprocessableEntity)

	// Check.
	wed := time.Date(2030, 3, 6, 10, 0, 0, 0, time.UTC) // mercoledì
	sat := time.Date(2030, 3, 9, 10, 0, 0, 0, time.UTC)
	check := func(facts map[string]any, at time.Time) (bool, string) {
		var ok bool
		var why string
		e.tx(func(ctx context.Context, tx pgx.Tx) error {
			var err error
			ok, why, err = changemodel.Check(ctx, tx, "mcs-1", facts, at)
			return err
		})
		return ok, why
	}
	minor := map[string]any{"tipo_intervento": "Minor", "application.criticality": "high"}
	if ok, why := check(minor, wed); !ok || !strings.Contains(why, "rispetta il modello MCS-1") {
		t.Fatalf("change conforme: %v %s", ok, why)
	}
	if ok, why := check(map[string]any{"tipo_intervento": "Major", "application.criticality": "high"}, wed); ok || !strings.Contains(why, "non rispetta la condizione") {
		t.Fatalf("condizione falsa: %v %s", ok, why)
	}
	if ok, why := check(map[string]any{"tipo_intervento": "Minor", "application.criticality": "critical"}, wed); ok || !strings.Contains(why, "non rispetta la condizione") {
		t.Fatalf("applicazione critica: %v %s", ok, why)
	}
	if ok, why := check(minor, sat); ok || !strings.Contains(why, "fuori da quella del modello") || !strings.Contains(why, "lunedì–venerdì") {
		t.Fatalf("fuori finestra: %v %s", ok, why)
	}
	if ok, why := check(minor, time.Time{}); ok || !strings.Contains(why, "non ha una finestra") {
		t.Fatalf("senza finestra: %v %s", ok, why)
	}
	if ok, why := check(minor, time.Date(2100, 3, 5, 10, 0, 0, 0, time.UTC)); ok || !strings.Contains(why, "è scaduto") {
		t.Fatalf("oltre la scadenza: %v %s", ok, why)
	}
	if ok, why := check(minor, wed.Add(-24*time.Hour)); !ok {
		t.Fatalf("martedì: %v %s", ok, why)
	}
	var okNo bool
	var whyNo string
	e.tx(func(ctx context.Context, tx pgx.Tx) (err error) {
		okNo, whyNo, err = changemodel.Check(ctx, tx, "MCS-99", minor, wed)
		return
	})
	if okNo || !strings.Contains(whyNo, "non esiste") {
		t.Fatalf("modello inesistente: %v %s", okNo, whyNo)
	}

	// Revoca proposta: il modello non vale più per i change nuovi, finché il CAB non decide.
	e.autore.do("POST", "/api/v1/change-models/MCS-1/revocation", map[string]any{}, http.StatusUnprocessableEntity)
	rv := e.autore.do("POST", "/api/v1/change-models/MCS-1/revocation", map[string]any{"reason": "Due correttivi hanno rotto il login"}, http.StatusOK)
	if rv["active"] != false || !strings.Contains(rv["why"].(string), "proposta la revoca") || rv["revoke_reason"] == nil {
		t.Fatalf("revoca proposta: %v", rv)
	}
	e.autore.do("POST", "/api/v1/change-models/MCS-1/revocation", map[string]any{"reason": "ancora"}, http.StatusUnprocessableEntity)
	if ok, why := check(minor, wed); ok || !strings.Contains(why, "proposta la revoca") {
		t.Fatalf("durante la proposta: %v %s", ok, why)
	}
	// Una seduta nuova, alla convocazione, riceve il punto di revoca; il CAB la respinge: il modello torna a valere.
	m2 := e.meeting(14)
	cv := e.pres.do("POST", "/api/v1/governance/meetings/"+m2+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	if it := items(cv)["MCS-1"]; it == nil || it["purpose"] != "revocation" || it["proposed"] != true {
		t.Fatalf("punto di revoca: %v", cv["items"])
	}
	e.pres.do("POST", "/api/v1/governance/meetings/"+m2+"/status", map[string]any{"status": "held"}, http.StatusOK)
	e.pres.do("PUT", "/api/v1/governance/meetings/"+m2+"/attendance", map[string]any{"attendance": []any{map[string]any{"member_id": e.pres.member, "present": true}}}, http.StatusOK)
	// Un punto di revoca ammette solo approvata o respinta (non la presa d'atto) e la respinta chiede il perché.
	e.pres.do("POST", "/api/v1/governance/meetings/"+m2+"/items/MCS-1/decision", map[string]any{"decision": "informational"}, http.StatusUnprocessableEntity)
	e.pres.do("POST", "/api/v1/governance/meetings/"+m2+"/items/MCS-1/decision", map[string]any{"decision": "rejected"}, http.StatusUnprocessableEntity)
	e.pres.do("POST", "/api/v1/governance/meetings/"+m2+"/items/MCS-1/decision", map[string]any{"decision": "rejected", "note": "Il guasto era nel rilascio, non nel modello"}, http.StatusOK)
	got = e.admin.do("GET", "/api/v1/change-models/MCS-1", nil, http.StatusOK)
	if got["state"] != "Approvato" || got["active"] != true || got["revoke_reason"] != nil {
		t.Fatalf("revoca respinta: %v", got)
	}
	if ok, why := check(minor, wed); !ok {
		t.Fatalf("dopo la revoca respinta: %v %s", ok, why)
	}
	// Seconda proposta, stavolta il CAB revoca.
	e.autore.do("POST", "/api/v1/change-models/MCS-1/revocation", map[string]any{"reason": "Un altro guasto"}, http.StatusOK)
	m3 := e.meeting(21)
	e.pres.do("POST", "/api/v1/governance/meetings/"+m3+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	e.hold(m3)
	e.pres.do("POST", "/api/v1/governance/meetings/"+m3+"/items/MCS-1/decision", map[string]any{"decision": "approved", "note": "Da riscrivere"}, http.StatusOK)
	got = e.admin.do("GET", "/api/v1/change-models/MCS-1", nil, http.StatusOK)
	if got["state"] != "Revocato" || got["active"] != false {
		t.Fatalf("modello revocato: %v", got)
	}
	if ok, why := check(minor, wed); ok || !strings.Contains(why, "non è approvato") {
		t.Fatalf("dopo la revoca: %v %s", ok, why)
	}

	// Scadenza: un modello approvato la cui data è passata diventa «Scaduto» e non vale.
	m4 := e.autore.do("POST", "/api/v1/change-models", map[string]any{"title": "Riavvio servizio", "condition": "tipo_intervento: Minor", "valid_until": "2099-01-01"}, http.StatusCreated)
	e.autore.do("POST", "/api/v1/elements/"+m4["id"].(string)+"/transitions", map[string]any{"to": "In approvazione"}, http.StatusOK)
	// Senza condizione non si chiede l'approvazione.
	m5 := e.autore.do("POST", "/api/v1/change-models", map[string]any{"title": "Senza condizione"}, http.StatusCreated)
	e.autore.do("POST", "/api/v1/elements/"+m5["id"].(string)+"/transitions", map[string]any{"to": "In approvazione"}, http.StatusUnprocessableEntity)
	m6 := e.meeting(28)
	e.pres.do("POST", "/api/v1/governance/meetings/"+m6+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	e.hold(m6)
	e.pres.do("POST", "/api/v1/governance/meetings/"+m6+"/items/"+m4["key"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	e.sql(`update ext_change_model set valid_until = current_date - 1 where element_id::text = $1`, m4["id"])
	var okExp bool
	var whyExp string
	e.tx(func(ctx context.Context, tx pgx.Tx) (err error) {
		okExp, whyExp, err = changemodel.Check(ctx, tx, m4["key"].(string), map[string]any{"tipo_intervento": "Minor"}, time.Time{})
		return
	})
	if okExp || !strings.Contains(whyExp, "è scaduto") {
		t.Fatalf("modello scaduto: %v %s", okExp, whyExp)
	}
	l := e.admin.do("GET", "/api/v1/change-models", nil, http.StatusOK)["items"].([]any)
	states := map[string]string{}
	for _, x := range l {
		states[x.(map[string]any)["key"].(string)] = x.(map[string]any)["state"].(string)
	}
	if states[m4["key"].(string)] != "Scaduto" || states["MCS-1"] != "Revocato" {
		t.Fatalf("stati: %v", states)
	}
}

// Un punto di seduta ha uno scopo: la revisione a posteriori, la presa d'atto e la decisione con condizioni
// valgono per qualsiasi elemento (qui un modello standard), non solo per le richieste.
func TestOrdineDelGiornoPerScopo(t *testing.T) {
	e := newCABEnv(t, "scopo")
	mk := func(title string) map[string]any {
		return e.autore.do("POST", "/api/v1/change-models", map[string]any{"title": title, "condition": "tipo_intervento: Minor"}, http.StatusCreated)
	}
	m1, m2 := mk("Primo"), mk("Secondo")
	e.autore.do("POST", "/api/v1/elements/"+m1["id"].(string)+"/transitions", map[string]any{"to": "In approvazione"}, http.StatusOK)
	mid := e.meeting(7)
	e.pres.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	// Altri punti con scopo diverso, aggiunti a mano.
	e.pres.do("POST", "/api/v1/governance/meetings/"+mid+"/items", map[string]any{"element": m2["key"], "purpose": "retrospective_review"}, http.StatusOK)
	e.pres.do("POST", "/api/v1/governance/meetings/"+mid+"/items", map[string]any{"element": m1["key"], "purpose": "inventato"}, http.StatusUnprocessableEntity)
	e.hold(mid)
	mt := e.pres.do("GET", "/api/v1/governance/meetings/"+mid, nil, http.StatusOK)
	its := items(mt)
	if its[m1["key"].(string)]["purpose"] != "decision" || its[m2["key"].(string)]["purpose"] != "retrospective_review" {
		t.Fatalf("scopi: %v", mt["items"])
	}
	url := func(k any) string { return "/api/v1/governance/meetings/" + mid + "/items/" + k.(string) + "/decision" }
	// Revisione a posteriori: solo confermata, non confermata (con il perché) o rinviata; niente condizioni.
	e.pres.do("POST", url(m2["key"]), map[string]any{"decision": "approved_with_conditions", "condition_items": []any{map[string]any{"text": "x"}}}, http.StatusUnprocessableEntity)
	e.pres.do("POST", url(m2["key"]), map[string]any{"decision": "informational"}, http.StatusUnprocessableEntity)
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		if st, err := governanceReview(ctx, tx, m2["id"].(string)); err != nil || st != "da fare" {
			t.Fatalf("revisione da fare: %q %v", st, err)
		}
		return nil
	})
	e.pres.do("POST", url(m2["key"]), map[string]any{"decision": "approved"}, http.StatusOK)
	e.tx(func(ctx context.Context, tx pgx.Tx) error {
		if st, err := governanceReview(ctx, tx, m2["id"].(string)); err != nil || st != "confermata" {
			t.Fatalf("revisione confermata: %q %v", st, err)
		}
		return nil
	})
	// «Approvata con condizioni» su un elemento che non è una richiesta crea le condizioni da rispettare.
	e.seg.do("POST", url(m1["key"]), map[string]any{"decision": "approved_with_conditions", "note": "Sì, ma",
		"condition_items": []any{map[string]any{"text": "Prova prima in collaudo"}}}, http.StatusOK)
	c := e.admin.do("GET", "/api/v1/elements/"+m1["key"].(string)+"/approval-conditions", nil, http.StatusOK)
	if l, _ := c["items"].([]any); len(l) != 1 || l[0].(map[string]any)["text"] != "Prova prima in collaudo" {
		t.Fatalf("condizioni: %v", c)
	}
	got := e.admin.do("GET", "/api/v1/change-models/"+m1["key"].(string), nil, http.StatusOK)
	if got["state"] != "Approvato" {
		t.Fatalf("approvato con condizioni: %v", got)
	}
}

// Un incidente collegato a un change autorizzato da un modello standard propone la revoca di quel modello.
func TestIncidenteSuChangeProponeRevoca(t *testing.T) {
	e := newCABEnv(t, "inc")
	m := e.autore.do("POST", "/api/v1/change-models", map[string]any{"title": "Correttivo", "condition": "tipo_intervento: Minor"}, http.StatusCreated)
	e.autore.do("POST", "/api/v1/elements/"+m["id"].(string)+"/transitions", map[string]any{"to": "In approvazione"}, http.StatusOK)
	mid := e.meeting(7)
	e.pres.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	e.hold(mid)
	e.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/items/"+m["key"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusOK)
	// Finché il tipo change non c'è (arriva con il modulo dei change) ne uso uno finto: un elemento il cui tipo si chiama «change».
	rq := e.autore.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Aggiornamento libreria", "description": "Prova."}, http.StatusCreated)
	e.sql(`update element_types set key = 'change' where tenant_id::text = $1 and key = 'business_request'`, e.tenantID)
	chg := rq["id"].(string)
	e.sql(`insert into changes (tenant_id, number, title, element_id, authorized_at, authorized_via, authorization_ref)
		values ($1, 'CHG-1', 'Aggiornamento libreria', $2, now(), 'standard', $3)`, e.tenantID, chg, m["key"])
	inc := e.admin.do("POST", "/api/v1/incidents", map[string]any{"title": "Login rotto", "description": "Dopo l'aggiornamento.",
		"detected_at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/incidents/"+inc["key"].(string)+"/links", map[string]any{"target": chg}, http.StatusOK)
	got := e.admin.do("GET", "/api/v1/change-models/"+m["key"].(string), nil, http.StatusOK)
	if got["active"] != false || got["revoke_incident_id"] == nil || !strings.Contains(got["revoke_reason"].(string), inc["key"].(string)) {
		t.Fatalf("revoca proposta dall'incidente: %v", got)
	}
}

func governanceReview(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return governance.PostReviewState(ctx, tx, id)
}
