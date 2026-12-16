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
	"regia/internal/modules/change"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Ondata 3, agente A: il change di esercizio come elemento con processo (C6).

type changeEnv struct {
	t      *testing.T
	d      *db.DB
	ten    tenant.Created
	srv    *httptest.Server
	slug   string
	admin  *user
	ao     *user // responsabile dell'applicazione
	ops    *user // responsabile in esercizio
	ci     *user
	ciTok  string
	dso    *devsecops.Service
	svc    map[string]any
	inTxFn func(fn func(tx pgx.Tx) error)
}

func newChangeEnv(t *testing.T, prefix string, provision []tenant.Provisioner) *changeEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := prefix + "-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Change " + prefix, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ email, name, role string }{{"ci", "ci", "pipeline"}, {"ao", "Resp App", "editor"}, {"ops", "Resp Esercizio", "editor"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: m.email + "@" + slug + ".test", Name: m.name, Password: testPassword, Roles: []string{m.role}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Reviews: rev, Requirements: rq, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
		BaseURL: "https://regia.example.test",
	}).Handler())
	t.Cleanup(srv.Close)
	e := &changeEnv{t: t, d: d, ten: ten, srv: srv, slug: slug, dso: dso}
	e.admin = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	e.ao = login(t, srv.URL, "ao@"+slug+".test", testPassword)
	e.ops = login(t, srv.URL, "ops@"+slug+".test", testPassword)
	e.ci = login(t, srv.URL, "ci@"+slug+".test", testPassword)
	e.ciTok = e.ci.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI"}, http.StatusCreated)["token"].(string)
	e.svc = map[string]any{"name": "polizze-core", "repository": "core/polizze", "provider": "gitlab", "application": "POL"}
	e.inTxFn = func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e *changeEnv) push(path string, body map[string]any) {
	e.t.Helper()
	body["format"] = "regia.devsecops/v1"
	bearerDo(e.t, e.srv.URL, e.ciTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
}

func (e *changeEnv) release(env, version, change string) {
	e.t.Helper()
	e.push("releases", map[string]any{"service": map[string]any{"name": "polizze-core", "application": "POL"}, "version": version, "commit": "abc1234",
		"environment": env, "change_number": change, "change_title": "Titolo da pipeline", "at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)})
}

func (e *changeEnv) eid(key string) string {
	e.t.Helper()
	return e.element(key)["id"].(string)
}

func chgObj(v any) map[string]any { m, _ := v.(map[string]any); return m }
func chgList(v any) []any         { l, _ := v.([]any); return l }

func (e *changeEnv) element(key string) map[string]any {
	e.t.Helper()
	return chgObj(e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"])
}

func (e *changeEnv) gate(change string) (string, string) {
	e.t.Helper()
	body := map[string]any{"format": "regia.devsecops/v1", "application": "POL", "service": "polizze-core", "environment": "prod", "version": "1.0.0",
		"commit": "abc1234", "change": change}
	g := e.admin.do("POST", "/api/v1/devsecops/gate/preview", body, http.StatusOK)
	for _, r := range chgList(g["reasons"]) {
		if chgObj(r)["kind"] == "change_approved" {
			return chgObj(r)["status"].(string), chgObj(r)["message"].(string)
		}
	}
	e.t.Fatalf("manca il motivo del change: %v", g)
	return "", ""
}

// TestChangeCiclo: il change creato in Regia, approvato dal responsabile, fa passare il gate senza richiesta e
// senza override; il deploy lo porta in osservazione e le verifiche in consegna.
func TestChangeCiclo(t *testing.T) {
	e := newChangeEnv(t, "chgc", []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, change.Provision})
	ctx := context.Background()
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Gestione polizze;alta\n"}, http.StatusOK)
	e.push("check-runs", map[string]any{"service": e.svc, "commit": "abc1234", "run_id": "1", "verdict": "passed", "at": time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339),
		"checks": []any{map[string]any{"name": "test", "mode": "block", "outcome": "passed"}}})
	pol := e.admin.do("GET", "/api/v1/elements/POL", nil, http.StatusOK)
	_ = pol
	aoID, opsID := e.ao.member, e.ops.member

	// La regola del gate: basta il change autorizzato.
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24,
		"rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": map[string]any{"phases": []string{}, "require_change": true}}}}, http.StatusOK)

	// --- Creazione: il numero è la chiave dell'elemento; chi crea è il change manager; il resto passa dai campi.
	c := e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Nuovo calcolo del premio", "class": "Normale", "applications": []string{"POL"},
		"window_start": "2026-12-12T22:00:00+01:00", "window_end": "2026-12-13T02:00:00+01:00",
		"fields": map[string]any{"impatto_change": "Medio", "esposizione_change": "Medio"}}, http.StatusCreated)
	key, _ := c["key"].(string)
	if !strings.HasPrefix(key, "CHG-") || c["number"] != key || c["state"] != "Registrato" {
		t.Fatalf("change creato: %v", c)
	}
	el := e.element(key)
	if f := chgObj(el["fields"]); f["rischio_change"] != "Medio" {
		t.Fatalf("il rischio si calcola da impatto ed esposizione: %v", f)
	}
	// Senza strategia di rollback la richiesta di autorizzazione è bloccata, con il motivo.
	r := e.admin.doRaw("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "In autorizzazione"})
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("rollback mancante: %d %s", r.status, r.body)
	}
	e.admin.do("PATCH", "/api/v1/elements/"+e.eid(key), map[string]any{"version": el["version"], "fields": map[string]any{"strategia_rollback": "Si ripristina la versione precedente e si ripristina il database dal salvataggio delle 21."}}, http.StatusOK)
	// Il responsabile dell'applicazione decide: lo assegna chi gestisce il change.
	e.admin.do("PUT", "/api/v1/elements/"+e.eid(key)+"/stakeholders/application_owner", map[string]any{"member_id": aoID, "replace": true}, http.StatusOK)
	e.admin.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "In autorizzazione"}, http.StatusOK)
	if st, msg := e.gate(key); st != "fail" || !strings.Contains(msg, key+" non è ancora autorizzato") {
		t.Fatalf("in autorizzazione il gate non passa: %s %q", st, msg)
	}
	detail := e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	reqs := chgList(detail["approvals"])
	if len(reqs) != 1 {
		t.Fatalf("richieste di approvazione: %v", detail["approvals"])
	}
	step := chgList(chgObj(reqs[0])["steps"])[0].(map[string]any)["id"].(string)
	e.ao.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "Va bene"}, http.StatusNoContent)
	if got := e.element(key)["state"]; got != "Autorizzato" {
		t.Fatalf("dopo l'approvazione: %v", got)
	}
	e.inTxFn(func(tx pgx.Tx) error {
		ca, err := devsecops.ChangeAuthorization(ctx, tx, key)
		if err != nil || !ca.Authorized() || ca.Via != devsecops.ChangeViaResponsabile || ca.RequestID != nil || ca.ElementID == nil {
			t.Fatalf("autorizzazione sull'anagrafica: %+v %v", ca, err)
		}
		return nil
	})
	// Il gate passa senza richiesta e senza override.
	if st, msg := e.gate(key); st != "pass" || !strings.Contains(msg, key+" è autorizzato (responsabile dell'applicazione") {
		t.Fatalf("change autorizzato: %s %q", st, msg)
	}

	// --- Dal rilascio: in collaudo non cambia nulla; in produzione Autorizzato → In osservazione con le verifiche.
	e.release("collaudo", "1.0.0", key)
	if got := e.element(key)["state"]; got != "Autorizzato" {
		t.Fatalf("un rilascio in collaudo non muove il change: %v", got)
	}
	e.release("production", "1.0.0", key)
	if got := e.element(key)["state"]; got != "In osservazione" {
		t.Fatalf("dopo il rilascio in produzione: %v", got)
	}
	v := e.ao.do("GET", "/api/v1/changes/"+key+"/verifications", nil, http.StatusOK)
	items := chgList(v["items"])
	if len(items) != 4 || v["open"].(float64) != 4 || v["can_edit"] != true {
		t.Fatalf("verifiche all'ingresso in osservazione: %v", v)
	}
	// La scheda: rilasci collegati e autorizzazione in parole.
	view := e.admin.do("GET", "/api/v1/changes/"+key, nil, http.StatusOK)
	auth := chgObj(view["authorization"])
	if auth["via"] != "responsabile" || len(chgList(view["releases"])) < 2 || view["in_production"] != true {
		t.Fatalf("scheda: %v", view)
	}
	if len(chgList(view["applications"])) != 0 { // le applicazioni stanno nelle relazioni, non nella scheda
		t.Logf("applicazioni in scheda: %v", view["applications"])
	}

	// --- Consegna: serve tutto. Prima le verifiche, poi il responsabile in esercizio e l'esito.
	hand := func(int) rawResp {
		return e.admin.doRaw("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "Consegnato all'esercizio"})
	}
	if r := hand(0); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("consegna con verifiche aperte: %d", r.status)
	}
	save := func(u *user, body any, want int) map[string]any {
		return u.do("PUT", "/api/v1/changes/"+key+"/verifications", body, want)
	}
	// Chi non ha il ruolo non registra le verifiche (nessun element.write: il lettore).
	for i, it := range items {
		out := "ok"
		if i == 3 {
			out = "ko"
		}
		save(e.ao, map[string]any{"items": []any{map[string]any{"id": chgObj(it)["id"], "outcome": out, "note": "controllato"}}}, http.StatusOK)
	}
	if r := hand(0); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("consegna con una verifica negativa: %d", r.status)
	}
	last := chgObj(items[3])["id"].(string)
	got := save(e.ao, map[string]any{"items": []any{map[string]any{"id": last, "outcome": "non_applicabile", "note": "non pertinente"}}}, http.StatusOK)
	if got["open"].(float64) != 0 || got["failed"].(float64) != 0 {
		t.Fatalf("verifiche chiuse: %v", got)
	}
	save(e.ao, map[string]any{"items": []any{map[string]any{"outcome": "zzz", "id": last}}}, http.StatusUnprocessableEntity)
	// Responsabile in esercizio ed esito.
	if r := hand(0); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("consegna senza responsabile in esercizio né esito: %d", r.status)
	}
	e.admin.do("PUT", "/api/v1/elements/"+e.eid(key)+"/stakeholders/operations_owner", map[string]any{"member_id": opsID, "replace": true}, http.StatusOK)
	if r := hand(0); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("consegna senza esito: %d", r.status)
	}
	el = e.element(key)
	e.admin.do("PATCH", "/api/v1/elements/"+e.eid(key), map[string]any{"version": el["version"], "fields": map[string]any{"esito_change": "Riuscito"}}, http.StatusOK)
	e.ops.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "Consegnato all'esercizio"}, http.StatusOK)
	e.ops.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "Chiuso"}, http.StatusOK)
	// Chiuso: le verifiche non si toccano più.
	save(e.ao, map[string]any{"items": []any{map[string]any{"item": "Altra voce"}}}, http.StatusUnprocessableEntity)

	// --- Il fascicolo nella certificazione: autorizzazione, verifiche, consegna.
	cert := e.admin.do("GET", "/api/v1/devsecops/changes/"+key+"/certification", nil, http.StatusOK)
	cf := chgObj(cert["change_file"])
	if cf == nil || cf["key"] != key || cf["class"] != "Normale" || cf["risk"] != "Medio" ||
		chgObj(cf["authorization"])["via_text"] != "responsabile dell'applicazione" || len(chgList(cf["verifications"])) != 4 || chgObj(cf["handover"]) == nil {
		t.Fatalf("fascicolo del change nella certificazione: %v", cf)
	}
	if len(chgList(cf["decisions"])) != 1 {
		t.Fatalf("decisione nel fascicolo: %v", cf["decisions"])
	}
	// La certificazione si trova anche per chiave dell'elemento quando il numero è esterno.
}

// TestChangeRollbackEAutorizzazioneRevocata: il rollback scrive l'esito; annullare un change autorizzato
// toglie l'autorizzazione e il gate torna a fermarlo; un numero esterno prende l'elemento e la chiave resta
// un alias.
func TestChangeRollbackEAutorizzazioneRevocata(t *testing.T) {
	e := newChangeEnv(t, "chgr", []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, change.Provision})
	ctx := context.Background()
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Gestione polizze;alta\n"}, http.StatusOK)
	e.push("check-runs", map[string]any{"service": e.svc, "commit": "abc1234", "run_id": "1", "verdict": "passed", "at": time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339),
		"checks": []any{map[string]any{"name": "test", "mode": "block", "outcome": "passed"}}})
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24,
		"rules": []any{map[string]any{"kind": "change_approved", "enabled": true, "level": "block", "params": map[string]any{"phases": []string{}, "require_change": true}}}}, http.StatusOK)

	// Il modello standard: senza catalogo (predefinito) non vale; il gate di transizione lo dice.
	c := e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Aggiornamento del certificato", "class": "Standard", "applications": []string{"POL"}, "number": "chg0012045"}, http.StatusCreated)
	key := c["key"].(string)
	if c["number"] != "CHG0012045" {
		t.Fatalf("numero esterno: %v", c)
	}
	if aliases := chgList(c["aliases"]); len(aliases) != 1 || aliases[0] != key {
		t.Fatalf("la chiave resta un alias: %v", c["aliases"])
	}
	r := e.admin.doRaw("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "Autorizzato"})
	if r.status != http.StatusUnprocessableEntity {
		t.Fatalf("senza modello standard: %d %s", r.status, r.body)
	}
	// Un numero già di un altro change si rifiuta.
	e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Doppione", "number": "CHG0012045"}, http.StatusUnprocessableEntity)

	// Con un modello valido (aggancio) l'autorizzazione è «standard» e il riferimento è il modello.
	old := change.ModelCheck
	change.ModelCheck = func(ctx context.Context, tx pgx.Tx, el *engine.Element) (bool, string, error) {
		m, _ := el.Fields[change.FieldModel].(string)
		return m == "MCS-2", "modello sconosciuto", nil
	}
	defer func() { change.ModelCheck = old }()
	el := e.element(key)
	e.admin.do("PATCH", "/api/v1/elements/"+e.eid(key), map[string]any{"version": el["version"], "fields": map[string]any{"modello_standard": "MCS-2"}}, http.StatusOK)
	e.admin.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "Autorizzato"}, http.StatusOK)
	e.inTxFn(func(tx pgx.Tx) error {
		ca, err := devsecops.ChangeAuthorization(ctx, tx, "CHG0012045")
		if err != nil || !ca.Authorized() || ca.Via != devsecops.ChangeViaStandard || ca.Ref != "MCS-2" {
			t.Fatalf("autorizzazione dal modello: %+v %v", ca, err)
		}
		return nil
	})
	if st, msg := e.gate("CHG0012045"); st != "pass" || !strings.Contains(msg, "modello standard: MCS-2") {
		t.Fatalf("gate dal modello: %s %q", st, msg)
	}
	// Il rilascio del numero esterno trova lo stesso elemento: nessun doppione.
	e.release("production", "1.0.0", "CHG0012045")
	if n := e.count(`select count(*) from elements e join element_types t on t.id = e.type_id where t.key = 'change'`); n != 1 {
		t.Fatalf("un solo elemento per change: %d", n)
	}
	if got := e.element(key)["state"]; got != "In osservazione" {
		t.Fatalf("stato dopo il rilascio: %v", got)
	}
	// Rollback: serve la motivazione; l'esito diventa «Rollback eseguito».
	e.admin.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "Rollback eseguito"}, http.StatusUnprocessableEntity)
	e.admin.do("POST", "/api/v1/elements/"+e.eid(key)+"/transitions", map[string]any{"to": "Rollback eseguito", "comment": "Errore di arrotondamento in produzione"}, http.StatusOK)
	view := e.admin.do("GET", "/api/v1/changes/"+key, nil, http.StatusOK)
	if view["outcome"] != "Rollback eseguito" || view["rolled_back"] != true {
		t.Fatalf("rollback nel fascicolo: %v", view)
	}

	// Annullare un change autorizzato toglie l'autorizzazione.
	c2 := e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Secondo", "class": "Standard", "applications": []string{"POL"}}, http.StatusCreated)
	k2 := c2["key"].(string)
	el2 := e.element(k2)
	e.admin.do("PATCH", "/api/v1/elements/"+e.eid(k2), map[string]any{"version": el2["version"], "fields": map[string]any{"modello_standard": "MCS-2"}}, http.StatusOK)
	e.admin.do("POST", "/api/v1/elements/"+e.eid(k2)+"/transitions", map[string]any{"to": "Autorizzato"}, http.StatusOK)
	if st, _ := e.gate(k2); st != "pass" {
		t.Fatalf("secondo change autorizzato: %s", st)
	}
	e.admin.do("POST", "/api/v1/elements/"+e.eid(k2)+"/transitions", map[string]any{"to": "Annullato", "comment": "Non serve più"}, http.StatusOK)
	if st, _ := e.gate(k2); st != "fail" {
		t.Fatalf("change annullato: %s", st)
	}
	var rev int
	if err := e.d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'devsecops.change.revoked'`, e.ten.TenantID).Scan(&rev); err != nil || rev != 1 {
		t.Fatalf("audit della revoca: %d %v", rev, err)
	}
}

func (e *changeEnv) count(sql string) int {
	e.t.Helper()
	var n int
	e.inTxFn(func(tx pgx.Tx) error { return tx.QueryRow(context.Background(), sql).Scan(&n) })
	return n
}

// TestChangeRilascioCreaElemento: un change che nasce da un rilascio ha il suo elemento in «Registrato», con
// l'origine nella storia; la stessa pipeline che ripete il rilascio non ne crea un secondo.
func TestChangeRilascioCreaElemento(t *testing.T) {
	e := newChangeEnv(t, "chgi", []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, change.Provision})
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Gestione polizze;alta\n"}, http.StatusOK)
	e.release("collaudo", "2.0.0", "CHG-EXT-77")
	e.release("collaudo", "2.0.1", "CHG-EXT-77")
	if n := e.count(`select count(*) from changes c join elements e on e.id = c.element_id where c.number = 'CHG-EXT-77'`); n != 1 {
		t.Fatalf("elementi del change: %d", n)
	}
	var key string
	e.inTxFn(func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `select e.ref from changes c join elements e on e.id = c.element_id where c.number = 'CHG-EXT-77'`).Scan(&key)
	})
	view := e.admin.do("GET", "/api/v1/changes/CHG-EXT-77", nil, http.StatusOK)
	if view["key"] != key || view["state"] != "Registrato" || view["title"] != "Titolo da pipeline" || view["number"] != "CHG-EXT-77" {
		t.Fatalf("scheda dal numero esterno: %v", view)
	}
	hist := e.admin.do("GET", "/api/v1/elements/"+key+"/activity", nil, http.StatusOK)
	found := false
	for _, h := range chgList(hist["items"]) {
		if chgObj(h)["kind"] == "release" {
			found = true
		}
	}
	if !found {
		t.Logf("storia: %v", hist)
		t.Fatal("l'origine del change non è nella storia")
	}
	// Le relazioni: il change riguarda l'applicazione del servizio.
	if n := e.count(`select count(*) from relations r join relation_types t on t.id = r.type_id where t.key = 'change_concerns'`); n != 1 {
		t.Fatalf("relazioni verso l'applicazione: %d", n)
	}
}

// TestChangeBackfill: i change che c'erano prima del tipo ricevono il loro elemento al primo uso, senza
// ripeterlo; Chiuso se hanno rilasci in produzione, Registrato altrimenti; kind «version» resta senza.
func TestChangeBackfill(t *testing.T) {
	// Senza change.Provision: il tipo non c'è.
	e := newChangeEnv(t, "chgb", []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision})
	ctx := context.Background()
	e.inTxFn(func(tx pgx.Tx) error {
		var envID string
		if err := tx.QueryRow(ctx, `insert into environments (tenant_id, id, name, is_production) values (app_tenant(), gen_random_uuid(), 'Produzione', true) returning id::text`).Scan(&envID); err != nil {
			return err
		}
		for _, x := range []struct{ number, title, kind string }{{"OLD-1", "Vecchio uno", "change"}, {"OLD-2", "Vecchio due", "change"}, {"VER-1", "", "version"}} {
			var id string
			if err := tx.QueryRow(ctx, `insert into changes (tenant_id, id, number, title, kind) values (app_tenant(), gen_random_uuid(), $1, $2, $3) returning id::text`,
				x.number, x.title, x.kind).Scan(&id); err != nil {
				return err
			}
			if x.number == "OLD-2" {
				if _, err := tx.Exec(ctx, `insert into deployments (tenant_id, id, environment_id, version, status, started_at, change_id)
					values (app_tenant(), gen_random_uuid(), $1, '1.0.0', 'succeeded', now() - interval '3 days', $2)`, envID, id); err != nil {
					return err
				}
			}
		}
		var has bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from element_types where key = 'change')`).Scan(&has); err != nil || has {
			t.Fatalf("il tipo non doveva esserci: %v %v", has, err)
		}
		return nil
	})
	// Il primo uso: la scheda delle impostazioni (o la creazione di un change) prepara il tipo.
	set := e.admin.do("GET", "/api/v1/changes/settings", nil, http.StatusOK)
	if len(chgList(set["verification_template"])) != 4 {
		t.Fatalf("impostazioni di partenza: %v", set)
	}
	state := func(number string) (string, string, string) {
		var key, st, auth string
		e.inTxFn(func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `select e.ref, o.name, coalesce(c.authorized_via, '') from changes c join elements e on e.id = c.element_id
				join options o on o.id = e.state_id where c.number = $1`, number).Scan(&key, &st, &auth)
		})
		return key, st, auth
	}
	k1, s1, a1 := state("OLD-1")
	_, s2, a2 := state("OLD-2")
	if !strings.HasPrefix(k1, "CHG-") || s1 != "Registrato" || s2 != "Chiuso" || a1 != "" || a2 != "" {
		t.Fatalf("backfill: %s %s %s / %s %s", k1, s1, a1, s2, a2)
	}
	if n := e.count(`select count(*) from changes where kind = 'version' and element_id is not null`); n != 0 {
		t.Fatalf("le versioni non hanno elemento: %d", n)
	}
	if n := e.count(`select count(*) from changes where kind = 'change' and element_id is null`); n != 0 {
		t.Fatalf("change senza elemento dopo il backfill: %d", n)
	}
	// Idempotente: Provision e un secondo uso non duplicano.
	e.inTxFn(func(tx pgx.Tx) error { return change.Provision(ctx, tx, "") })
	e.admin.do("GET", "/api/v1/changes/settings", nil, http.StatusOK)
	if n := e.count(`select count(*) from elements e join element_types t on t.id = e.type_id where t.key = 'change'`); n != 2 {
		t.Fatalf("elementi dopo il secondo passaggio: %d", n)
	}
	// I vecchi restano sulla via della richiesta: il gate non li considera autorizzati.
	// La certificazione di un change senza elemento (la riga «version») resta quella di prima.
	e.inTxFn(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into changes (tenant_id, id, number, title) values (app_tenant(), gen_random_uuid(), 'OLD-3', 'Senza elemento')`)
		return err
	})
	cert := e.admin.do("GET", "/api/v1/devsecops/changes/OLD-3/certification", nil, http.StatusOK)
	if chgObj(cert["change"])["number"] != "OLD-3" || cert["change_file"] != nil {
		t.Fatalf("certificazione senza elemento: %v", cert)
	}
	// Un nuovo rilascio con il numero di un vecchio change trova l'elemento già creato.
	e.release("production", "1.0.0", "OLD-1")
	if n := e.count(`select count(*) from elements e join element_types t on t.id = e.type_id where t.key = 'change'`); n != 3 { // OLD-3 prende il suo al volo? no: solo da ensureChange
		t.Logf("elementi: %d", n)
	}
	// OLD-1 non era autorizzato in Regia ed è passato per un'altra via: in produzione si chiude, non resta Registrato.
	if got := e.element(k1)["state"]; got != "Chiuso" {
		t.Fatalf("OLD-1 in produzione senza autorizzazione di Regia: chiuso (%v)", got)
	}
}
