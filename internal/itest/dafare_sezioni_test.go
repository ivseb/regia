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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/finance"
	"regia/internal/modules/grc"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// «Da fare» completo (verifica di usabilità, G1 e G23): le sezioni nuove portano le voci giuste alla
// persona giusta, e niente voci di altri. Richieste da far avanzare (presa in carico, approvazione da
// chiedere, esecuzione da avviare, richiesta rimandata al richiedente), anche riservate; SAL e
// deliverable da accettare con la notifica al PMO quando manca il PM e l'elenco nella Panoramica;
// work package proposti al team; prese visione obbligatorie e documenti da rivedere.

type dafareEnv struct {
	t     *testing.T
	slug  string
	ten   tenant.Created
	srv   *httptest.Server
	users map[string]*user
}

func newDafareEnv(t *testing.T) *dafareEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("dfs-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision, knowledge.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Da fare", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	people := map[string]tenant.MemberInput{
		"req":    {Roles: []string{"editor"}},
		"dm1":    {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"dm2":    {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"pmo":    {Roles: []string{"viewer"}, Groups: []string{"PMO"}},
		"pm":     {Roles: []string{"viewer"}},
		"spo":    {Roles: []string{"viewer"}},
		"lead":   {Roles: []string{"viewer"}},
		"vendor": {},
		"anna":   {Roles: []string{"viewer"}},
		"altro":  {Roles: []string{"viewer"}},
	}
	for name, in := range people {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", strings.ToUpper(name[:1])+name[1:], testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	kb := knowledge.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Knowledge: kb,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &dafareEnv{t: t, slug: slug, ten: ten, srv: srv, users: map[string]*user{}}
	e.users["admin"] = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	for name := range people {
		e.users[name] = login(t, srv.URL, name+"@"+slug+".test", testPassword)
	}
	return e
}

// section restituisce le voci di una sezione di «Da fare» per la persona.
func (e *dafareEnv) section(who, name string) []map[string]any {
	e.t.Helper()
	out := []map[string]any{}
	for _, it := range e.users[who].do("GET", "/api/v1/todo", nil, http.StatusOK)[name].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

// find cerca la voce dell'elemento (per id o chiave) nella sezione.
func (e *dafareEnv) find(who, name, ref string) map[string]any {
	e.t.Helper()
	for _, it := range e.section(who, name) {
		if it["id"] == ref || it["key"] == ref {
			return it
		}
	}
	return nil
}

// setUpProject: il progetto nato dalla richiesta approvata non ha PM né piano, e «Da fare» propone di
// impostarlo invece di «Avvia l'esecuzione» (verifica per compiti). Qui gli si danno il PM e una milestone.
func (e *dafareEnv) setUpProject(pm, requestID string) {
	e.t.Helper()
	it := e.find(pm, "requests", requestID)
	if it == nil || it["kind"] != "project_setup" || it["step"] != nil || it["context_key"] == nil {
		e.t.Fatalf("progetto da impostare: %v", it)
	}
	prj := it["context_key"].(string)
	admin := e.users["admin"]
	admin.do("PUT", "/api/v1/elements/"+prj+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": e.users[pm].member}, http.StatusOK)
	if it := e.find(pm, "requests", requestID); it == nil || it["kind"] != "project_setup" {
		e.t.Fatalf("progetto con il PM ma senza piano: %v", it)
	}
	admin.do("POST", "/api/v1/projects/"+prj+"/items", map[string]any{"kind": "milestone", "title": "Collaudo", "date": "2031-06-30"}, http.StatusCreated)
}

func (e *dafareEnv) count(who, name string) int {
	e.t.Helper()
	return int(e.users[who].do("GET", "/api/v1/todo/count", nil, http.StatusOK)[name].(float64))
}

func (e *dafareEnv) move(who, id, to, comment string) {
	e.t.Helper()
	e.users[who].do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to, "comment": comment}, http.StatusOK)
}

func TestDaFareRichiesteDaFarAvanzare(t *testing.T) {
	e := newDafareEnv(t)
	u := e.users
	newReq := func(title string) string {
		r := u["req"].do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": u["spo"].member,
			"estimate_low_cents": 2_000_000, "estimate_high_cents": 3_000_000}, http.StatusCreated)
		return r["id"].(string)
	}
	none := func(id string, who ...string) {
		t.Helper()
		for _, w := range who {
			if it := e.find(w, "requests", id); it != nil {
				t.Fatalf("%s vede una voce non sua: %v", w, it)
			}
		}
	}

	// Una richiesta in bozza non chiede niente a nessuno.
	r1 := newReq("Archivio digitale")
	none(r1, "req", "dm1", "dm2", "pmo", "altro")

	// Inviata: tutto il demand management la vede da prendere in carico, con il passaggio pronto.
	e.move("req", r1, "Inviata", "")
	for _, w := range []string{"dm1", "dm2"} {
		it := e.find(w, "requests", r1)
		if it == nil || it["kind"] != "take" || it["step"].(map[string]any)["to"] != "Triage" || it["step"].(map[string]any)["label"] != "Prendi in carico" {
			t.Fatalf("%s: richiesta da prendere in carico: %v", w, it)
		}
	}
	none(r1, "req", "pmo", "spo", "altro") // l'amministratore è nel demand management dal provisioning
	if n := e.count("dm2", "requests"); n != 1 {
		t.Fatalf("conteggio delle richieste di dm2: %d", n)
	}
	if tot := e.count("dm2", "total"); tot < 1 {
		t.Fatalf("il totale del menu non conta le richieste: %d", tot)
	}

	// dm1 la prende in carico (ne diventa responsabile): sparisce per tutti. In Prioritizzazione senza
	// budget approvato l'approvazione non si può chiedere: il responsabile la vede ferma, con il motivo
	// (unione_usabilita_test.go), gli altri no.
	e.move("dm1", r1, "Triage", "")
	none(r1, "dm1", "dm2")
	e.move("dm1", r1, "Valutazione", "")
	e.move("dm1", r1, "Prioritizzazione", "")
	if it := e.find("dm1", "requests", r1); it == nil || len(it["step"].(map[string]any)["blocked"].([]any)) == 0 {
		t.Fatalf("richiesta ferma per il budget: %v", it)
	}
	none(r1, "dm2", "pmo")

	// Con il budget approvato è pronta: la vede il responsabile, non il resto del gruppo né il PMO.
	budgetApprovato(t, r1)
	it := e.find("dm1", "requests", r1)
	if it == nil || it["kind"] != "approval" || it["step"].(map[string]any)["to"] != "Approvazione" || len(it["step"].(map[string]any)["blocked"].([]any)) != 0 {
		t.Fatalf("richiesta pronta per l'approvazione: %v", it)
	}
	none(r1, "dm2", "pmo", "req")

	// Approvata: l'esecuzione la avvia il PMO o il PM. Con il PM di persona la vede solo lui.
	e.move("dm1", r1, "Approvazione", "")
	none(r1, "dm1")
	for _, s := range u["spo"].do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		step := s.(map[string]any)
		if step["element_id"] == r1 {
			u["spo"].do("POST", "/api/v1/approvals/steps/"+step["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
		}
	}
	if s := u["admin"].do("GET", "/api/v1/elements/"+r1, nil, http.StatusOK)["element"].(map[string]any)["state"]; s != "Pianificazione" {
		t.Fatalf("fase dopo l'approvazione: %v", s)
	}
	u["admin"].do("PUT", "/api/v1/elements/"+r1+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": u["pm"].member}, http.StatusOK)
	e.setUpProject("pm", r1)
	it = e.find("pm", "requests", r1)
	// L'esecuzione si avvia sul progetto (P10): la richiesta dice «avanza con il progetto», senza un secondo «Avvia».
	if it == nil || it["kind"] != "project_follow" || it["step"] != nil || it["context_key"] == nil {
		t.Fatalf("richiesta che avanza con il progetto per il PM: %v", it)
	}
	none(r1, "pmo", "dm1", "dm2", "req", "spo")

	// Rimandata al richiedente: tocca a lui, con il motivo e chi l'ha rimandata.
	r2 := newReq("Firma digitale")
	e.move("req", r2, "Inviata", "")
	e.move("dm2", r2, "Bozza", "Manca il preventivo del fornitore")
	it = e.find("req", "requests", r2)
	if it == nil || it["kind"] != "resubmit" || it["note"] != "Manca il preventivo del fornitore" || it["by"] != "Dm2" || it["step"].(map[string]any)["to"] != "Inviata" {
		t.Fatalf("richiesta rimandata al richiedente: %v", it)
	}
	none(r2, "dm1", "dm2", "pmo", "altro")
	// Rinviata dalla pagina: torna al demand management.
	e.move("req", r2, "Inviata", "")
	none(r2, "req")
	if e.find("dm1", "requests", r2) == nil {
		t.Fatal("la richiesta rinviata non torna al demand management")
	}

	// Riservata: chi ha un ruolo la vede sempre (conf_can_see); qui il demand management la segue con
	// una sola persona, e il resto del gruppo non ne trova traccia.
	r3 := newReq("Acquisizione riservata")
	u["admin"].do("PUT", "/api/v1/elements/"+r3+"/stakeholders/demand_manager", map[string]any{"reason": "prova", "member_id": u["dm1"].member}, http.StatusOK)
	if _, err := needDB(t).Owner.Exec(context.Background(), `delete from stakeholders where tenant_id = $1 and element_id = $2 and group_id is not null`, e.ten.TenantID, r3); err != nil {
		t.Fatal(err)
	}
	u["admin"].do("PUT", "/api/v1/elements/"+r3+"/confidential", map[string]any{"on": true, "members": []string{u["dm1"].member}}, http.StatusOK)
	u["dm2"].do("GET", "/api/v1/elements/"+r3, nil, http.StatusNotFound)
	e.move("req", r3, "Inviata", "")
	if it := e.find("dm1", "requests", r3); it == nil || it["kind"] != "take" {
		t.Fatalf("la riservata manca a chi la vede: %v", it)
	}
	none(r3, "dm2", "pmo", "altro")
	for _, it := range e.section("dm2", "requests") {
		if it["title"] == "Acquisizione riservata" {
			t.Fatalf("titolo della riservata a chi non la vede: %v", it)
		}
	}
}

func TestDaFareProgettiSALeProposte(t *testing.T) {
	e := newDafareEnv(t)
	u := e.users
	admin := u["admin"]
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "IDP: secondo fattore", "template": "contract", "no_phases": true}, http.StatusCreated)
	pk, pid := pj["key"].(string), pj["id"].(string)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": u["pm"].member}, http.StatusOK)
	var pmoGroup string
	if err := needDB(t).Owner.QueryRow(context.Background(), `select id::text from groups where tenant_id = $1 and name = 'PMO'`, e.ten.TenantID).Scan(&pmoGroup); err != nil {
		t.Fatal(err)
	}
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/pmo", map[string]any{"reason": "prova", "group_id": pmoGroup}, http.StatusOK)
	wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Integrazione IDP",
		"delivery_mode": "supplier", "estimate_effort_days": 20}, http.StatusCreated)
	wpID, wpKey := wp["id"].(string), wp["key"].(string)
	admin.do("PUT", "/api/v1/plan-items/"+wpID+"/supplier", map[string]any{"contract_ref": "Ordine 14", "contract_amount_cents": 4_000_000,
		"contact_id": u["vendor"].member, "supplier_updates": true}, http.StatusOK)

	// Il fornitore dichiara un SAL: lo trova il PM, non il PMO né gli altri.
	sv := u["vendor"].do("POST", "/api/v1/plan-items/"+wpID+"/claims", map[string]any{"percent": 40, "amount_cents": 1_600_000, "note": "SAL di marzo"}, http.StatusCreated)
	claim := sv["claims"].([]any)[0].(map[string]any)
	it := e.find("pm", "projects", claim["key"].(string))
	if it == nil || it["kind"] != "claim" || it["context_key"] != pk || it["parent_key"] != wpKey || it["percent"] != 40.0 || it["amount_cents"] != 1_600_000.0 || it["note"] != "SAL di marzo" {
		t.Fatalf("SAL da accettare per il PM: %v", it)
	}
	for _, w := range []string{"pmo", "altro", "vendor", "lead"} {
		if n := e.count(w, "projects"); n != 0 {
			t.Fatalf("%s vede %d voci di progetto non sue", w, n)
		}
	}

	// Senza PM la voce e la notifica vanno al PMO.
	if _, err := needDB(t).Owner.Exec(context.Background(), `delete from stakeholders where tenant_id = $1 and element_id = $2
		and role_id = (select id from stakeholder_roles where tenant_id = $1 and key = 'project_manager')`, e.ten.TenantID, pid); err != nil {
		t.Fatal(err)
	}
	if e.find("pmo", "projects", claim["key"].(string)) == nil || e.count("pm", "projects") != 0 {
		t.Fatal("senza PM il SAL deve andare al PMO")
	}
	dl := admin.do("POST", "/api/v1/plan-items/"+wpID+"/deliverables", map[string]any{"title": "Documento di disegno"}, http.StatusCreated)
	delID := dl["deliverables"].([]any)[0].(map[string]any)["id"].(string)
	u["vendor"].do("POST", "/api/v1/deliverables/"+delID+"/deliver", map[string]any{"note": "in allegato"}, http.StatusOK)
	var notified bool
	for _, n := range u["pmo"].do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		m := n.(map[string]any)
		if p, _ := m["payload"].(map[string]any); m["kind"] == "project" && p["event"] == "deliverable_delivered" && p["no_pm"] == true {
			notified = true
		}
	}
	if !notified {
		t.Fatal("senza PM la consegna non arriva al PMO")
	}
	if it := e.find("pmo", "projects", delID); it == nil || it["kind"] != "deliverable" || it["title"] != "Documento di disegno" {
		t.Fatalf("deliverable da accettare per il PMO: %v", it)
	}
	if n := e.count("altro", "projects"); n != 0 {
		t.Fatalf("altro vede %d voci di progetto", n)
	}

	// Panoramica: l'elenco con il collegamento diretto; gli importi e la decisione solo a chi pianifica.
	w := admin.do("GET", "/api/v1/projects/"+pk+"/supplier-waiting", nil, http.StatusOK)["items"].([]any)
	if len(w) != 2 || w[0].(map[string]any)["can_decide"] != true || w[0].(map[string]any)["work_package"].(map[string]any)["key"] != wpKey {
		t.Fatalf("SAL e deliverable nella Panoramica: %v", w)
	}
	for _, x := range u["altro"].do("GET", "/api/v1/projects/"+pk+"/supplier-waiting", nil, http.StatusOK)["items"].([]any) {
		if m := x.(map[string]any); m["can_decide"] != false || m["amount_cents"] != nil {
			t.Fatalf("chi non pianifica: %v", m)
		}
	}
	// Accettato in un passo, sparisce.
	admin.do("POST", "/api/v1/progress-claims/"+claim["id"].(string)+"/decision", map[string]any{"outcome": "accepted"}, http.StatusOK)
	if e.find("pmo", "projects", claim["key"].(string)) != nil {
		t.Fatal("il SAL accettato è ancora da fare")
	}

	// Work package proposto al team: lo trova il referente con «Accetta», non chi non è del team.
	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": u["lead"].member}, http.StatusCreated)
	app := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "App", "delivery_mode": "agile",
		"team_id": team["id"], "estimate_effort_days": 8}, http.StatusCreated)
	if n := e.count("lead", "projects"); n != 0 {
		t.Fatalf("il work package da pianificare non è ancora del team: %d", n)
	}
	e.move("admin", app["id"].(string), "Proposto", "")
	it = e.find("lead", "projects", app["id"].(string))
	if it == nil || it["kind"] != "wp" || it["step"].(map[string]any)["to"] != "Accettato" || it["context_key"] != pk {
		t.Fatalf("work package proposto: %v", it)
	}
	for _, w := range []string{"altro", "vendor", "anna"} {
		if e.find(w, "projects", app["id"].(string)) != nil {
			t.Fatalf("%s vede il work package proposto", w)
		}
	}
	e.move("lead", app["id"].(string), "Accettato", "")
	if e.find("lead", "projects", app["id"].(string)) != nil {
		t.Fatal("il work package accettato è ancora da fare")
	}
}

func TestDaFareDocumenti(t *testing.T) {
	e := newDafareEnv(t)
	u := e.users
	u["admin"].do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	pg := u["admin"].do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Procedura di backup", "body": "# Backup\n\nOgni notte."}, http.StatusCreated)
	key, pageID := pg["page"].(map[string]any)["key"].(string), pg["page"].(map[string]any)["id"].(string)
	ctl := u["admin"].do("PUT", "/api/v1/kb/pages/"+key+"/control", map[string]any{"controlled": true, "review_months": 12,
		"reviewers": []string{u["altro"].member}, "approvers": []string{u["pm"].member}}, http.StatusOK)
	ver := int(ctl["page"].(map[string]any)["version"].(float64))

	// Presa visione obbligatoria: la trova chi deve confermare, non gli altri.
	aud := []map[string]any{{"kind": "member", "id": u["anna"].member}}
	rd := u["admin"].do("POST", "/api/v1/kb/pages/"+key+"/readings", map[string]any{"name": "Presa visione backup", "audience": aud, "version": ver,
		"due_date": time.Now().AddDate(0, 0, 10).Format(time.DateOnly)}, http.StatusCreated)
	it := e.find("anna", "readings", key)
	if it == nil || it["kind"] != "reading" || it["context"] != "Presa visione backup" || it["late"] != false || it["due"] == "" {
		t.Fatalf("presa visione: %v", it)
	}
	for _, w := range []string{"altro", "pm", "req"} {
		if n := e.count(w, "readings"); n != 0 {
			t.Fatalf("%s ha %d prese visione non sue", w, n)
		}
	}
	cID := rd["items"].([]any)[0].(map[string]any)["id"].(string)
	u["anna"].do("POST", "/api/v1/kb/readings/"+cID+"/confirm", map[string]any{"version": ver}, http.StatusOK)
	if n := e.count("anna", "readings"); n != 0 {
		t.Fatalf("presa visione confermata ancora da fare: %d", n)
	}

	// Documento in revisione: lo trovano revisore e approvatore, non gli altri.
	e.move("admin", pageID, "In revisione", "")
	// Chi deve firmare adesso lo trova tra le decisioni e non anche tra i controlli (K7); chi viene dopo lo
	// trova tra i controlli.
	for _, w := range []string{"altro", "pm"} {
		inDecisioni := false
		for _, x := range e.users[w].do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if x.(map[string]any)["element_key"] == key {
				inDecisioni = true
			}
		}
		it := e.find(w, "checks", key)
		if inDecisioni {
			if it != nil {
				t.Fatalf("%s: documento da firmare sia nelle decisioni sia nei controlli", w)
			}
			continue
		}
		if it == nil || it["kind"] != "document" || it["context_key"] != "DOC" {
			t.Fatalf("%s: documento da rivedere: %v", w, it)
		}
	}
	for _, w := range []string{"anna", "req"} {
		if n := e.count(w, "checks"); n != 0 {
			t.Fatalf("%s ha %d controlli non suoi", w, n)
		}
	}
}

// Conformità e scadenze: evidenze da validare (mai a chi le ha caricate), richieste dell'auditor,
// notifiche alle autorità da inviare e violazioni GDPR da notificare, ognuna solo a chi tocca.
func TestDaFareConformitaEScadenze(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("dfc-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, reviews.Provision, requirements.Provision, grc.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Conformità", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"co":     {Roles: []string{"compliance_officer"}, Groups: []string{"Compliance"}},
		"co2":    {Roles: []string{"compliance_officer"}, Groups: []string{"Compliance"}},
		"own":    {Roles: []string{"editor"}},
		"aud":    {MemberType: "auditor", Roles: []string{"auditor"}},
		"im":     {Roles: []string{"incident_manager"}, Groups: []string{"Incident management"}},
		"dpo":    {Roles: []string{"dpo"}},
		"viewer": {Roles: []string{"viewer"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	rq := requirements.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Work: work.Register(eng), Risk: risk.Register(eng, ap), Reviews: reviews.Register(eng), Requirements: rq, GRC: grc.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	e := &dafareEnv{t: t, slug: slug, srv: srv, users: map[string]*user{}}
	for _, n := range []string{"admin", "co", "co2", "own", "aud", "im", "dpo", "viewer"} {
		e.users[n] = login(t, srv.URL, n+"@"+slug+".test", testPassword)
	}
	u := e.users
	nobody := func(section, ref string, who ...string) {
		t.Helper()
		for _, w := range who {
			if it := e.find(w, section, ref); it != nil {
				t.Fatalf("%s vede una voce non sua in %s: %v", w, section, it)
			}
		}
	}

	// Evidenze da validare: a chi ha grc.admin, mai a chi l'ha caricata.
	u["co"].do("POST", "/api/v1/grc/starters/dora", map[string]any{"enable": true}, http.StatusCreated)
	ctl := u["co"].do("POST", "/api/v1/grc/controls", map[string]any{"title": "Prove di ripristino", "owner_id": u["own"].member,
		"requirements": []any{map[string]any{"ref": "dora:Art. 9"}}}, http.StatusCreated)
	ckey := ctl["key"].(string)
	ev := u["own"].do("POST", "/api/v1/grc/evidence", map[string]any{"controls": []string{ckey}, "kind": "link", "title": "Verbale di marzo",
		"url": "https://ci.example.test/v/a"}, http.StatusCreated)
	evKey := ev["key"].(string)
	for _, w := range []string{"co", "co2"} {
		if it := e.find(w, "checks", evKey); it == nil || it["kind"] != "evidence" || it["by"] != "own" {
			t.Fatalf("%s: evidenza da validare: %v", w, it)
		}
	}
	nobody("checks", evKey, "own", "viewer", "aud", "admin")
	mine := u["co"].do("POST", "/api/v1/grc/evidence", map[string]any{"controls": []string{ckey}, "kind": "link", "title": "Verbale di aprile",
		"url": "https://ci.example.test/v/b"}, http.StatusCreated)["key"].(string)
	nobody("checks", mine, "co")
	if e.find("co2", "checks", mine) == nil {
		t.Fatal("l'evidenza di co deve andare a co2")
	}
	u["co"].do("POST", "/api/v1/grc/evidence/"+evKey+"/validate", map[string]any{}, http.StatusOK)
	nobody("checks", evKey, "co", "co2")

	// Richiesta dell'auditor: al responsabile del controllo, con la scadenza.
	period := map[string]any{"title": "Revisione DORA", "framework": "dora", "controls": []string{ckey},
		"period_from": time.Now().AddDate(0, -3, 0).Format(time.DateOnly), "period_to": time.Now().AddDate(0, 3, 0).Format(time.DateOnly)}
	eng1 := u["aud"].do("POST", "/api/v1/grc/audit/engagements", period, http.StatusCreated)
	due := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	rq1 := u["aud"].do("POST", "/api/v1/grc/audit/engagements/"+eng1["id"].(string)+"/requests", map[string]any{"control": ckey, "title": "Verbale firmato",
		"body": "Serve la versione firmata.", "due": due}, http.StatusCreated)
	it := e.find("own", "audit", rq1["id"].(string))
	if it == nil || it["kind"] != "audit" || it["context_key"] != ckey || it["due"] != due || it["title"] != "Verbale firmato" {
		t.Fatalf("richiesta dell'auditor: %v", it)
	}
	nobody("audit", rq1["id"].(string), "co", "co2", "aud", "viewer", "im")
	u["own"].do("POST", "/api/v1/grc/audit/requests/"+rq1["id"].(string)+"/answer", map[string]any{"response": "Allegato", "url": "https://wiki.example.test/r"}, http.StatusOK)
	nobody("audit", rq1["id"].(string), "own")

	// Violazione GDPR: un incidente su un'applicazione con dati personali, rilevato 80 ore fa.
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nORD;Gestione ordini;alta;no;personali;;Commercio elettronico\n"
	u["admin"].do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	inc := u["im"].do("POST", "/api/v1/incidents", map[string]any{"title": "Accessi anomali agli ordini", "description": "Creato dai test.",
		"detected_at": time.Now().Add(-80 * time.Hour).UTC().Format(time.RFC3339), "impacted": []string{"ORD"}}, http.StatusCreated)
	incKey := inc["key"].(string)
	// Finché il DPO non l'ha valutato, l'incidente non è una violazione: nessuna scadenza.
	if it = e.find("dpo", "deadlines", incKey); it != nil {
		t.Fatalf("incidente da valutare senza scadenza: %v", it)
	}
	u["dpo"].do("PUT", "/api/v1/privacy/breaches/"+inc["element"].(map[string]any)["id"].(string), map[string]any{"personal": true}, http.StatusOK)
	it = e.find("dpo", "deadlines", incKey)
	if it == nil || it["kind"] != "breach" || it["late"] != true {
		t.Fatalf("violazione da notificare per il DPO: %v", it)
	}
	for _, w := range []string{"viewer", "own", "co"} {
		if n := e.count(w, "deadlines"); n != 0 {
			t.Fatalf("%s ha %d scadenze normative non sue", w, n)
		}
	}

	// Notifiche alle autorità: un fermo di 5 ore in due paesi è significativo per la NIS2.
	sig := u["im"].do("POST", "/api/v1/incidents", map[string]any{"title": "Portale clienti fermo", "description": "Il portale non risponde.",
		"detected_at": time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339), "downtime_minutes": 300, "member_states": 2, "cause": "cyber"}, http.StatusCreated)
	sigKey := sig["key"].(string)
	u["im"].do("POST", "/api/v1/incidents/"+sigKey+"/classify", nil, http.StatusOK)
	var notes int
	for _, x := range e.section("im", "deadlines") {
		if x["kind"] == "notification" && x["key"] == sigKey {
			notes++
			if x["due"] == "" || x["context"] == "" {
				t.Fatalf("notifica senza scadenza o schema: %v", x)
			}
		}
	}
	if notes == 0 {
		t.Fatalf("nessuna notifica da inviare per l'incident manager: %v", e.section("im", "deadlines"))
	}
	for _, w := range []string{"viewer", "dpo", "own"} {
		for _, x := range e.section(w, "deadlines") {
			if x["kind"] == "notification" {
				t.Fatalf("%s vede una notifica alle autorità: %v", w, x)
			}
		}
	}
}

// Test, sicurezza e continuità: le esecuzioni assegnate al tester, le vulnerabilità assegnate e quelle
// scadute senza assegnatario del team che guido, le BIA in revisione a chi le approva.
func TestDaFareTestSicurezzaBIA(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("dft-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Test e sicurezza", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, grc.Provision, knowledge.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Work: work.Register(eng), Risk: risk.Register(eng, ap), GRC: grc.Register(eng), Knowledge: knowledge.Register(eng, ap), Devsecops: devsecops.Register(eng, nil),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": true, "continuity": true}}, http.StatusOK)
	e := &dafareEnv{t: t, slug: slug, srv: srv, users: map[string]*user{"admin": admin}}
	for name, roles := range map[string][]string{"qa": {"test_manager"}, "tester": {"tester"}, "tester2": {"tester"}, "bcm": {"continuity_manager"}, "dm": {"editor"},
		"lead": {"viewer"}, "dev": {"viewer"}, "viewer": {"viewer"}} {
		var groups []string
		if strings.HasPrefix(name, "tester") {
			groups = []string{"PMO"} // i due tester sono colleghi dello stesso gruppo
		}
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles, Groups: groups}); err != nil {
			t.Fatal(err)
		}
		e.users[name] = login(t, srv.URL, name+"@"+slug+".test", testPassword)
	}
	u := e.users

	// --- Test: le esecuzioni assegnate al tester, con il ciclo.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": u["lead"].member}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nORD;Gestione ordini;critica;sì;personali;Ordini;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	const tb = "/api/v1/testing"
	sp := u["qa"].do("GET", tb+"/spaces", nil, http.StatusOK)["items"].([]any)
	if len(sp) == 0 {
		t.Fatal("nessuno spazio per i test")
	}
	space := sp[0].(map[string]any)["key"].(string)
	f := u["qa"].do("POST", tb+"/folders", map[string]any{"space": space, "name": "Ordini"}, http.StatusCreated)
	c1 := u["qa"].do("POST", tb+"/cases", map[string]any{"space": space, "folder_id": f["id"], "title": "Nuovo ordine",
		"steps": []any{map[string]any{"action": "Apri il carrello", "expected": "Compare il carrello"}}}, http.StatusCreated)
	cy := u["qa"].do("POST", tb+"/cycles", map[string]any{"name": "Regressione 2.5", "application": "ORD", "version": "2.5.0", "environment": "collaudo"}, http.StatusCreated)
	u["qa"].do("POST", tb+"/cycles/"+cy["id"].(string)+"/items", map[string]any{"folder": f["id"], "assignee": u["tester"].member}, http.StatusOK)
	ts := e.section("tester", "tests")
	if len(ts) != 1 || ts[0]["kind"] != "test" || ts[0]["key"] != c1["key"] || ts[0]["context"] != "Regressione 2.5" || ts[0]["context_id"] != cy["id"] || ts[0]["resume"] == true {
		t.Fatalf("esecuzioni assegnate al tester: %v", ts)
	}
	for _, w := range []string{"qa", "viewer", "lead"} {
		if n := e.count(w, "tests"); n != 0 {
			t.Fatalf("%s ha %d test non suoi", w, n)
		}
	}
	// Chi esegue test e non ha casi propri vede i cicli aperti dei colleghi del gruppo (L20): «Hai finito» non è vero.
	// Basta il ruolo «Tester», anche senza aver mai avuto un caso.
	if x := e.section("tester2", "tests"); len(x) != 1 || x[0]["kind"] != "test_cycle" || x[0]["context_id"] != cy["id"] || x[0]["assignee"] != "tester" {
		t.Fatalf("tester2 vede il ciclo del collega: %v", x)
	}
	f2 := u["qa"].do("POST", tb+"/folders", map[string]any{"space": space, "name": "Fumo"}, http.StatusCreated)
	u["qa"].do("POST", tb+"/cases", map[string]any{"space": space, "folder_id": f2["id"], "title": "Accesso",
		"steps": []any{map[string]any{"action": "Apri il sito", "expected": "Compare la home"}}}, http.StatusCreated)
	cy2 := u["qa"].do("POST", tb+"/cycles", map[string]any{"name": "Fumo 2.5", "application": "ORD", "version": "2.5.0", "environment": "collaudo"}, http.StatusCreated)
	u["qa"].do("POST", tb+"/cycles/"+cy2["id"].(string)+"/items", map[string]any{"folder": f2["id"], "assignee": u["tester2"].member}, http.StatusOK)
	t1 := e.section("tester", "tests") // il suo caso e, dei colleghi, il ciclo «Fumo 2.5»
	if len(t1) != 2 || t1[0]["kind"] != "test" || t1[1]["kind"] != "test_cycle" || t1[1]["context_id"] != cy2["id"] || t1[1]["note"] != "1" || t1[1]["assignee"] != "tester2" {
		t.Fatalf("il tester vede il ciclo del collega: %v", t1)
	}
	t2 := e.section("tester2", "tests")
	if len(t2) != 2 || t2[1]["kind"] != "test_cycle" || t2[1]["context_id"] != cy["id"] || t2[1]["assignee"] != "tester" {
		t.Fatalf("il collega vede il ciclo del tester: %v", t2)
	}
	// Un ciclo con casi che nessuno ha ancora preso si vede lo stesso.
	cy3 := u["qa"].do("POST", tb+"/cycles", map[string]any{"name": "Libero 2.5", "application": "ORD", "version": "2.5.0", "environment": "collaudo"}, http.StatusCreated)
	u["qa"].do("POST", tb+"/cycles/"+cy3["id"].(string)+"/items", map[string]any{"folder": f2["id"]}, http.StatusOK)
	if x := e.section("tester", "tests"); len(x) != 3 || x[2]["context_id"] != cy3["id"] || x[2]["note"] != "1" || x[2]["assignee"] != nil {
		t.Fatalf("il ciclo senza assegnatari: %v", x)
	}
	if n := e.count("qa", "tests"); n != 0 {
		t.Fatalf("chi non esegue test non vede i cicli del gruppo: %d", n)
	}

	// --- Sicurezza: un report con due vulnerabilità scadute sull'applicazione del team Ordini.
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	svc := map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}
	push("releases", map[string]any{"service": svc, "version": "1.4.0", "environment": "prod", "at": "2026-11-20T09:00:00Z"})
	match := func(id, sev, pkg string) map[string]any {
		return map[string]any{"vulnerability": map[string]any{"id": id, "severity": sev},
			"artifact": map[string]any{"name": pkg, "version": "1.0.0", "type": "npm", "purl": "pkg:npm/" + pkg + "@1.0.0"}}
	}
	push("vuln-reports", map[string]any{"service": svc, "version": "1.4.0", "scanned_at": "2026-11-20T08:10:00Z",
		"report": map[string]any{"matches": []any{match("CVE-2026-31001", "Critical", "lodash"), match("CVE-2026-31002", "High", "express")}}})
	byCVE := func(who, section, cve string) map[string]any {
		for _, x := range e.section(who, section) {
			if x["key"] == cve {
				return x
			}
		}
		return nil
	}
	for _, cve := range []string{"CVE-2026-31001", "CVE-2026-31002"} {
		if it := byCVE("lead", "security", cve); it == nil || it["kind"] != "vuln_team" || it["late"] != true || it["note"] != "Ordini" || it["context_key"] == "" {
			t.Fatalf("vulnerabilità scaduta del team per il referente: %v", it)
		}
	}
	for _, w := range []string{"dev", "viewer", "tester"} {
		if n := e.count(w, "security"); n != 0 {
			t.Fatalf("%s ha %d vulnerabilità non sue", w, n)
		}
	}
	// Assegnata a dev: passa a lui e il referente non la vede più tra quelle senza assegnatario.
	crit := byCVE("lead", "security", "CVE-2026-31001")["id"].(string)
	u["dm"].do("POST", "/api/v1/devsecops/vuln/bulk", map[string]any{"ids": []string{crit}, "action": "assign", "assignee": u["dev"].member}, http.StatusOK)
	if it := byCVE("dev", "security", "CVE-2026-31001"); it == nil || it["kind"] != "vuln" || it["severity"] != "critical" {
		t.Fatalf("vulnerabilità assegnata: %v", it)
	}
	if byCVE("lead", "security", "CVE-2026-31001") != nil || byCVE("lead", "security", "CVE-2026-31002") == nil {
		t.Fatal("il referente deve vedere solo le scadute senza assegnatario")
	}

	// --- BIA in revisione: a chi le approva.
	const cb = "/api/v1/continuity"
	admin.do("POST", "/api/v1/architecture/capabilities", map[string]any{"name": "Ordini", "code": "CAP-ORD"}, http.StatusCreated)
	bia := u["bcm"].do("POST", cb+"/bia", map[string]any{"capability": "CAP-ORD"}, http.StatusCreated)
	grid := map[string]any{}
	for _, c := range []string{"economico", "normativo", "reputazionale", "clienti"} {
		row := map[string]any{}
		for i, h := range []string{"1h", "4h", "1g", "3g", "1s"} {
			row[h] = i + 1
		}
		grid[c] = row
	}
	u["bcm"].do("PUT", cb+"/bia/"+bia["key"].(string), map[string]any{"impacts": grid, "mtpd_minutes": 240, "rto_minutes": 60, "rpo_minutes": 15}, http.StatusOK)
	if n := e.count("bcm", "checks"); n != 0 {
		t.Fatalf("BIA in bozza già da approvare: %d", n)
	}
	e.move("bcm", bia["id"].(string), "In revisione", "")
	if it := e.find("bcm", "checks", bia["id"].(string)); it == nil || it["kind"] != "bia" || it["context"] != "Ordini" {
		t.Fatalf("BIA da approvare: %v", it)
	}
	for _, w := range []string{"viewer", "dm", "qa"} {
		if n := e.count(w, "checks"); n != 0 {
			t.Fatalf("%s ha %d controlli non suoi", w, n)
		}
	}
}

// P9: i work package di un progetto annullato non sono più da accettare, e nemmeno i SAL in attesa.
func TestDaFareProgettoAnnullatoNonChiedeNiente(t *testing.T) {
	e := newDafareEnv(t)
	u := e.users
	admin := u["admin"]
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto da annullare", "template": "contract", "no_phases": true}, http.StatusCreated)
	pk := pj["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": u["pm"].member}, http.StatusOK)
	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": u["lead"].member}, http.StatusCreated)
	app := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "App", "delivery_mode": "agile",
		"team_id": team["id"], "estimate_effort_days": 8}, http.StatusCreated)
	e.move("admin", app["id"].(string), "Proposto", "")
	if e.find("lead", "projects", app["id"].(string)) == nil {
		t.Fatal("il work package proposto di un progetto attivo è da accettare")
	}
	e.move("admin", pj["id"].(string), "Annullato", "Non serve più")
	if it := e.find("lead", "projects", app["id"].(string)); it != nil {
		t.Fatalf("il work package di un progetto annullato è ancora da accettare: %v", it)
	}
	// Le nuove chiavi della risposta ci sono sempre, vuote per chi non ha niente.
	r := u["pm"].do("GET", "/api/v1/todo", nil, http.StatusOK)
	if _, ok := r["stalled"].([]any); !ok || r["quiet_windows"] != 0.0 || r["releases"] != nil {
		t.Fatalf("progetti fermi, finestre quiete e rilasci: %v", r)
	}
}
