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
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// tracEnv: test e accettazione del business: un progetto con la sua referente di business (solo
// il ruolo «Richiedente»), il responsabile dei test, un tester, il PM e un estraneo.
type tracEnv struct {
	t                                     *testing.T
	slug                                  string
	tenantID                              string
	admin, qa, tester, pm, ref, ref2, apr *user
	url                                   string
}

func newTracEnv(t *testing.T) *tracEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	eng := engine.New()
	ap := approval.Register(eng)
	rq := requirements.Register(eng, ap)
	kb := knowledge.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Requirements: rq, Devsecops: devsecops.Register(eng, rq), GRC: grc.Register(eng), Knowledge: kb,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	slug := strings.ReplaceAll("acc-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Accettazione", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, reviews.Provision, requirements.Provision, work.Provision,
			grc.Provision, projects.Provision, knowledge.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	e := &tracEnv{t: t, slug: slug, tenantID: ten.TenantID, url: srv.URL, admin: login(t, srv.URL, "admin@"+slug+".test", testPassword)}
	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": true}}, http.StatusOK)
	for name, roles := range map[string][]string{"qa": {"test_manager"}, "tester": {"tester"}, "pm": {"viewer"}, "ref": {"requester"}, "ref2": {"viewer"}, "apr": {"editor"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	l := func(n string) *user { return login(t, srv.URL, n+"@"+slug+".test", testPassword) }
	e.qa, e.tester, e.pm, e.ref, e.ref2, e.apr = l("qa"), l("tester"), l("pm"), l("ref"), l("ref2"), l("apr")
	return e
}

// Accettazione firmata dal business: tipo e progetto del ciclo, criteri di uscita, firma dal passo senza il ruolo
// «Lettore», decadenza della firma, fatti per i cancelli, regola «UAT firmato» del gate, matrice di tracciabilità,
// documento controllato firmato senza leggere lo spazio.
func TestAccettazioneFirmata(t *testing.T) {
	e := newTracEnv(t)
	const base = "/api/v1/testing"
	admin, qa, tester, pm, ref, altro := e.admin, e.qa, e.tester, e.pm, e.ref, e.ref2
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini online", "code": "ORD"}, http.StatusCreated)
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale ordini", "template": "mixed"}, http.StatusCreated)
	pk := pj["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": pm.member}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/business_owner", map[string]any{"reason": "prova", "member_id": ref.member}, http.StatusOK)

	// Un epic e due story sotto il progetto; i casi ne verificano una sola.
	epic := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Ordini"}, http.StatusCreated)
	s1 := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Nuovo ordine", "parent": epic["key"]}, http.StatusCreated)
	s2 := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Storico ordini", "parent": epic["key"]}, http.StatusCreated)
	if _, err := testDB.Owner.Exec(context.Background(), `update elements set parent_id = (select id from elements where ref = $1) where ref = $2`, pk, epic["key"]); err != nil {
		t.Fatal(err)
	}
	step := func(a, x string) map[string]any { return map[string]any{"action": a, "expected": x} }
	mk := func(title string, verifies ...string) string {
		c := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": title, "steps": []any{step("Fai", "Succede")}, "verifies": verifies}, http.StatusCreated)
		return c["key"].(string)
	}
	c1, c2 := mk("Ordine con carta", s1["key"].(string)), mk("Ordine con bonifico", s1["key"].(string))
	c3 := mk("Storico vuoto")

	// --- Tipo, progetto e criteri ------------------------------------------------------------
	qa.do("POST", base+"/cycles", map[string]any{"name": "UAT", "kind": "boh"}, http.StatusUnprocessableEntity)
	qa.do("POST", base+"/cycles", map[string]any{"name": "UAT", "project": "ORD-999"}, http.StatusUnprocessableEntity)
	cy := qa.do("POST", base+"/cycles", map[string]any{"name": "UAT 1.0", "application": "ORD", "version": "1.0.0", "change_number": "CHG-9000", "kind": "accettazione", "project": pk}, http.StatusCreated)
	cid := cy["id"].(string)
	if cy["kind"] != "accettazione" || obj(cy["project"])["key"] != pk || obj(cy["acceptance"])["status"] != "none" {
		t.Fatalf("ciclo di accettazione: %s", jsonString(cy))
	}
	qa.do("POST", base+"/cycles/"+cid+"/items", map[string]any{"cases": []string{c1, c2}, "assignee": tester.member}, http.StatusOK)
	if n := len(list(qa.do("GET", base+"/cycles?kind=accettazione&project="+pk, nil, http.StatusOK)["items"])); n != 1 {
		t.Fatalf("filtri tipo e progetto: %d", n)
	}
	if n := len(list(qa.do("GET", base+"/cycles?kind=sistema", nil, http.StatusOK)["items"])); n != 0 {
		t.Fatalf("filtro tipo: %d", n)
	}

	// Nessun caso eseguito: la richiesta è rifiutata e dice quali righe mancano.
	r := qa.doRaw("POST", base+"/cycles/"+cid+"/acceptance", nil)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.testing.exit_not_met") || !strings.Contains(r.body, "ne mancano") {
		t.Fatalf("criteri non soddisfatti: %d %s", r.status, r.body)
	}
	cv := qa.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)
	if ex := obj(cv["exit"]); ex["met"] != false || len(list(ex["lines"])) < 4 {
		t.Fatalf("criteri di uscita: %s", jsonString(cv["exit"]))
	}
	run := func(key string, status string) {
		t.Helper()
		var itemID string
		for _, it := range list(qa.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)["items"]) {
			if obj(it)["case_key"] == key {
				itemID = obj(it)["id"].(string)
			}
		}
		rn := tester.do("POST", base+"/items/"+itemID+"/runs", nil, http.StatusOK)
		tester.do("PUT", base+"/runs/"+rn["id"].(string)+"/steps/1", map[string]any{"status": status}, http.StatusOK)
		tester.do("POST", base+"/runs/"+rn["id"].(string)+"/finish", map[string]any{}, http.StatusOK)
	}
	run(c1, "passed")
	run(c2, "failed")
	if r := qa.doRaw("POST", base+"/cycles/"+cid+"/acceptance", nil); r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "falliti") {
		t.Fatalf("un caso fallito blocca la richiesta: %d %s", r.status, r.body)
	}
	// Abbassare i criteri del ciclo è una scelta di chi li imposta: con zero falliti tollerati torna a non andare, con uno sì.
	qa.do("PUT", base+"/cycles/"+cid, map[string]any{"exit_criteria": map[string]any{"max_failed": 1}}, http.StatusOK)
	// Si rifà il caso fallito: passa.
	run(c2, "passed")
	qa.do("PUT", base+"/cycles/"+cid, map[string]any{"exit_criteria": map[string]any{}}, http.StatusOK)

	// Chi non è né del progetto né dei test non chiede l'accettazione.
	altro.do("POST", base+"/cycles/"+cid+"/acceptance", nil, http.StatusForbidden)
	// Il PM del progetto la chiede anche senza testing.write.
	req := pm.do("POST", base+"/cycles/"+cid+"/acceptance", nil, http.StatusOK)
	if obj(req["acceptance"])["status"] != "requested" {
		t.Fatalf("accettazione richiesta: %s", jsonString(req["acceptance"]))
	}
	pm.do("POST", base+"/cycles/"+cid+"/acceptance", nil, http.StatusUnprocessableEntity) // già chiesta (duplicato)
	qa.do("PUT", base+"/cycles/"+cid, map[string]any{"kind": "sistema"}, http.StatusUnprocessableEntity)

	// --- La referente di business trova il passo e firma, con il solo ruolo Richiedente -------------
	ref.do("GET", "/api/v1/testing/cycles/"+cid, nil, http.StatusForbidden) // non legge gli elementi: il ciclo lo vede solo dal passo
	var stepID string
	for _, it := range list(ref.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"]) {
		if m := obj(it); m["approval_subject"] == "test_acceptance" && m["element_key"] == pk {
			stepID = m["step_id"].(string)
			if m["element_type"] != "project" {
				t.Fatalf("tipo dell'elemento nel passo: %v", m)
			}
		}
	}
	if stepID == "" {
		t.Fatal("la referente di business non ha il passo di accettazione nella posta")
	}
	altro.do("GET", "/api/v1/approvals/steps/"+stepID+"/signature", nil, http.StatusForbidden)
	rv := ref.do("GET", "/api/v1/approvals/steps/"+stepID+"/signature", nil, http.StatusOK)
	review := obj(rv["review"])
	if rv["kind"] != "test_acceptance" || obj(review["cycle"])["name"] != "UAT 1.0" || len(list(review["cases"])) != 2 || obj(review["exit"])["met"] != true || rv["decided"] != nil {
		t.Fatalf("riepilogo da firmare: %s", jsonString(rv))
	}
	// La pagina mostra i dati fotografati alla richiesta, e finché non cambiano non avvisa.
	if review["snapshot_at"] == nil || review["changed"] == true {
		t.Fatalf("fotografia della richiesta: %v %v", review["snapshot_at"], review["changed"])
	}
	if m := obj(review["matrix"]); len(list(m["rows"])) == 0 {
		t.Fatalf("matrice ridotta: %s", jsonString(m))
	}
	// Chi ha chiesto non firma (qui il PM non è assegnatario: il passo non è suo).
	pm.do("POST", "/api/v1/approvals/steps/"+stepID+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	ref.do("POST", "/api/v1/approvals/steps/"+stepID+"/decision", map[string]any{"decision": "approved", "comment": "Provato con il mio team"}, http.StatusNoContent)
	// Riaprendo il collegamento la pagina dice chi ha firmato, quando e con quale nota.
	if dd := obj(ref.do("GET", "/api/v1/approvals/steps/"+stepID+"/signature", nil, http.StatusOK)["decided"]); dd["outcome"] != "approved" || dd["note"] != "Provato con il mio team" || dd["by"] == "" {
		t.Fatalf("decisione già presa: %v", dd)
	}
	cv = qa.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)
	if a := obj(cv["acceptance"]); a["status"] != "signed" || a["signed_by"] != "ref" || a["note"] != "Provato con il mio team" {
		t.Fatalf("ciclo firmato: %s", jsonString(cv["acceptance"]))
	}
	cond := func(src string) bool {
		t.Helper()
		return admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": src, "element": pk}, http.StatusOK)["result"] == true
	}
	if !cond("accettazione_firmata: sì") || cond("accettazione_firmata: no") {
		t.Fatal("il fatto accettazione_firmata deve essere vero dopo la firma")
	}

	// --- Gate di rilascio: regola «UAT firmato» -------------------------------------------------
	rule := map[string]any{"kind": "acceptance", "enabled": true, "level": "block", "params": map[string]any{}}
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{rule}, "override_enabled": false, "override_hours": 24}, http.StatusOK)
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{
		map[string]any{"kind": "acceptance", "enabled": true, "level": "block", "params": map[string]any{"kinds": []string{"boh"}}}}}, http.StatusUnprocessableEntity)
	gate := func(version string) map[string]any {
		return admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": "ORD", "environment": "prod", "version": version}, http.StatusOK)
	}
	if g := gate("1.0.0"); g["result"] != "pass" || !strings.Contains(jsonString(g["reasons"]), "firmato da ref") {
		t.Fatalf("gate con la firma: %s", jsonString(g))
	}
	if g := gate("9.9.9"); g["result"] != "fail" || !strings.Contains(jsonString(g["reasons"]), "Manca l'accettazione del business per ORD 9.9.9") {
		t.Fatalf("gate senza ciclo: %s", jsonString(g))
	}
	for _, ver := range []string{"1.0.1", ""} {
		g := admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": "ORD", "environment": "prod", "version": ver, "change": "CHG-9000"}, http.StatusOK)
		if g["result"] != "fail" || !strings.Contains(jsonString(g["reasons"]), "CHG-9000") {
			t.Fatalf("firma trasferita: %s", jsonString(g))
		}
	}
	qa.do("PUT", base+"/cycles/"+cid, map[string]any{"version": "1.0.1"}, http.StatusUnprocessableEntity)
	if g := gate("1.0.0"); g["result"] != "pass" {
		t.Fatalf("firma alterata: %s", jsonString(g))
	}
	// Con una condizione («non per le emergenze») il change d'emergenza del rilascio la spegne; senza change vale.
	conRegola := func(params map[string]any, status int) {
		admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": false, "override_hours": 24, "rules": []any{
			map[string]any{"kind": "acceptance", "enabled": true, "level": "block", "params": params}}}, status)
	}
	conRegola(map[string]any{"when": "oppure oppure"}, http.StatusUnprocessableEntity)
	conRegola(map[string]any{"when": "-classe_change: Emergenza"}, http.StatusOK)
	em := admin.do("POST", "/api/v1/changes", map[string]any{"title": "Correzione urgente degli ordini", "class": "Emergenza", "applications": []string{"ORD"}}, http.StatusCreated)
	if g := admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": "ORD", "environment": "prod", "version": "9.9.9", "change": em["number"]}, http.StatusOK); g["result"] != "pass" || !strings.Contains(jsonString(g["reasons"]), "L'UAT non è richiesto") {
		t.Fatalf("gate con il change d'emergenza: %s", jsonString(g))
	}
	if g := gate("9.9.9"); g["result"] != "fail" {
		t.Fatalf("gate senza change, con la condizione: %s", jsonString(g))
	}
	conRegola(map[string]any{}, http.StatusOK)

	// --- La firma decade se cambia un esito: un caso nuovo nel ciclo --------------------------------
	qa.do("POST", base+"/cycles/"+cid+"/items", map[string]any{"cases": []string{c3}}, http.StatusOK)
	cv = qa.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)
	if obj(cv["acceptance"])["status"] != "none" || cond("accettazione_firmata: sì") {
		t.Fatalf("la firma doveva decadere: %s", jsonString(cv["acceptance"]))
	}
	if g := gate("1.0.0"); g["result"] != "fail" || !strings.Contains(jsonString(g["reasons"]), "non firmato") {
		t.Fatalf("gate con la firma decaduta: %s", jsonString(g))
	}
	acts := jsonString(admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK))
	_ = acts

	// --- Respinta: il ciclo si corregge e si richiede ----------------------------------------------
	run(c3, "passed")
	qa.do("POST", base+"/cycles/"+cid+"/acceptance", nil, http.StatusOK)
	for _, it := range list(ref.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"]) {
		if m := obj(it); m["approval_subject"] == "test_acceptance" {
			stepID = m["step_id"].(string)
		}
	}
	ref.do("POST", "/api/v1/approvals/steps/"+stepID+"/decision", map[string]any{"decision": "rejected"}, http.StatusUnprocessableEntity) // serve la nota
	ref.do("POST", "/api/v1/approvals/steps/"+stepID+"/decision", map[string]any{"decision": "rejected", "comment": "Manca il caso sui resi"}, http.StatusNoContent)
	if a := obj(qa.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)["acceptance"]); a["status"] != "rejected" || a["note"] != "Manca il caso sui resi" || a["can_request"] != true {
		t.Fatalf("accettazione respinta: %s", jsonString(a))
	}

	// --- Matrice di tracciabilità ----------------------------------------------------------------------
	m := qa.do("GET", "/api/v1/projects/"+pk+"/traceability", nil, http.StatusOK)
	rows := list(m["rows"])
	byKey := map[string]map[string]any{}
	for _, x := range rows {
		byKey[obj(obj(x)["element"])["key"].(string)] = obj(x)
	}
	if len(rows) != 3 || byKey[s2["key"].(string)]["covered"] != false || byKey[s1["key"].(string)]["covered"] != true || byKey[epic["key"].(string)]["covered"] != true {
		t.Fatalf("matrice: %s", jsonString(m))
	}
	if obj(rows[0])["covered"] != false || obj(obj(rows[0])["element"])["key"] != s2["key"] {
		t.Fatalf("i non coperti stanno in cima: %s", jsonString(rows[0]))
	}
	if got := obj(byKey[s1["key"].(string)]["outcomes"])["accettazione"]; got != "passed" {
		t.Fatalf("esito accettazione della story: %v", byKey[s1["key"].(string)])
	}
	if obj(byKey[s1["key"].(string)]["business"])["key"] != epic["key"] || len(list(byKey[s1["key"].(string)]["cases"])) != 2 {
		t.Fatalf("requisito di business e casi: %s", jsonString(byKey[s1["key"].(string)]))
	}
	if sum := obj(m["summary"]); sum["uncovered"].(float64) != 1 {
		t.Fatalf("totali: %v", sum)
	}
	if only := list(qa.do("GET", "/api/v1/projects/"+pk+"/traceability?uncovered=true", nil, http.StatusOK)["rows"]); len(only) != 1 {
		t.Fatalf("solo non coperti: %d", len(only))
	}
	assertChannel(t, admin, pk, qa, "trace", true)
	assertChannel(t, admin, pk, ref, "trace", false)
	ref.do("GET", "/api/v1/projects/"+pk+"/traceability.csv", nil, http.StatusForbidden)
	csv := qa.raw("/api/v1/projects/"+pk+"/traceability.csv", http.StatusOK)
	lines := strings.Split(strings.TrimSpace(csv), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], "Requisito funzionale") || !strings.Contains(lines[0], "Esito accettazione") ||
		!strings.Contains(lines[1], s2["key"].(string)) || !strings.Contains(lines[1], "non coperto") || !strings.Contains(csv, "superato") {
		t.Fatalf("CSV: %q", csv)
	}
	ref.do("GET", "/api/v1/projects/"+pk+"/traceability", nil, http.StatusForbidden) // la referente non legge gli elementi

	// --- Impostazioni: criteri predefiniti per tipo -----------------------------------------------------------
	st := qa.do("GET", base+"/settings", nil, http.StatusOK)
	if d := obj(obj(st["exit_defaults"])["accettazione"]); d["requirements_covered"] != true || d["min_executed_pct"].(float64) != 100 {
		t.Fatalf("criteri predefiniti: %s", jsonString(st["exit_defaults"]))
	}
	qa.do("PUT", base+"/settings", map[string]any{"exit_defaults": map[string]any{"sistema": map[string]any{"min_executed_pct": 90}}}, http.StatusOK)
	st = qa.do("GET", base+"/settings", nil, http.StatusOK)
	if d := obj(obj(st["exit_defaults"])["sistema"]); d["min_executed_pct"].(float64) != 90 {
		t.Fatalf("criteri dell'organizzazione: %s", jsonString(st["exit_defaults"]))
	}
	tester.do("PUT", base+"/settings", map[string]any{"exit_defaults": map[string]any{"sistema": map[string]any{"min_executed_pct": 10}}}, http.StatusForbidden)
}

// Un documento controllato lo firma anche chi non legge lo spazio: la referente di business con il solo ruolo
// «Richiedente» firma la sua pagina dal passo e non vede le altre pagine dello spazio.
func TestDocumentoControllatoFirmatoSenzaLeggereLoSpazio(t *testing.T) {
	e := newTracEnv(t)
	admin, ref, apr := e.admin, e.ref, e.apr
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	strategy := admin.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Test strategy", "template": "policy"}, http.StatusCreated)["page"].(map[string]any)
	other := admin.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Procedura riservata"}, http.StatusCreated)["page"].(map[string]any)
	sk, ok := strategy["key"].(string), other["key"].(string)
	ref.do("GET", "/api/v1/kb/pages/"+sk, nil, http.StatusNotFound)
	// Revisore e approvatore non devono leggere lo spazio: leggono solo la versione da decidere, dal passo.
	admin.do("PUT", "/api/v1/kb/pages/"+sk+"/control", map[string]any{"controlled": true, "review_months": 12,
		"reviewers": []string{ref.member}, "approvers": []string{apr.member}}, http.StatusOK)
	admin.do("PUT", "/api/v1/kb/pages/"+sk, map[string]any{"body": "# Strategia\n\nCosa proviamo e come.", "base_version": int(strategy["version"].(float64)), "note": "bozza"}, http.StatusOK)
	admin.do("POST", "/api/v1/elements/"+strategy["id"].(string)+"/transitions", map[string]any{"to": "In revisione"}, http.StatusOK)
	var stepID string
	for _, it := range ref.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["element_key"] == sk {
			stepID = m["step_id"].(string)
			if m["element_type"] != "page" {
				t.Fatalf("tipo dell'elemento: %v", m)
			}
		}
	}
	if stepID == "" {
		t.Fatal("la referente non ha il passo di revisione del documento")
	}
	rv := ref.do("GET", "/api/v1/approvals/steps/"+stepID+"/signature", nil, http.StatusOK)
	pg, _ := rv["page"].(map[string]any)
	if rv["kind"] != "page" || pg["key"] != sk || !strings.Contains(pg["body"].(string), "Cosa proviamo") {
		t.Fatalf("versione da firmare: %s", jsonString(rv))
	}
	// Non legge né la pagina né le altre.
	for _, k := range []string{sk, ok} {
		if code, _, _ := ref.get("/api/v1/kb/pages/" + k); code != http.StatusNotFound && code != http.StatusForbidden {
			t.Fatalf("la pagina %s non si deve leggere: %d", k, code)
		}
	}
	e.apr.do("GET", "/api/v1/approvals/steps/"+stepID+"/signature", nil, http.StatusForbidden) // non è il suo passo (decide dopo)
	ref.do("POST", "/api/v1/approvals/steps/"+stepID+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
}
