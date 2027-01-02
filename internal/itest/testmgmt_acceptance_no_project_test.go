//go:build devtools

package itest

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/devtools/fakealm"
	almconn "regia/internal/modules/devsecops/connectors/alm"
	"regia/internal/platform/secretbox"
)

const testCycles = "/api/v1/testing/cycles"

// uatEnv aggiunge a tracEnv ciò che serve per firmare senza progetto: un caso, la sua esecuzione e il passo di firma.
type uatEnv struct {
	*tracEnv
	testCase string
}

func newUATEnv(t *testing.T) *uatEnv {
	e := &uatEnv{tracEnv: newTracEnv(t)}
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini online", "code": "ORD"}, http.StatusCreated)
	e.testCase = e.qa.do("POST", "/api/v1/testing/cases", map[string]any{"space": "WEB", "title": "Ordine con carta",
		"steps": []any{map[string]any{"action": "Fai", "expected": "Succede"}}}, http.StatusCreated)["key"].(string)
	return e
}

// passedCycle crea un ciclo di accettazione con un caso superato: manca solo la firma.
func (e *uatEnv) passedCycle(in map[string]any) string {
	e.t.Helper()
	in["kind"], in["exit_criteria"] = "acceptance", map[string]any{"requirements_covered": false}
	id := e.qa.do("POST", testCycles, in, http.StatusCreated)["id"].(string)
	e.qa.do("POST", testCycles+"/"+id+"/items", map[string]any{"cases": []string{e.testCase}, "assignee": e.tester.member}, http.StatusOK)
	e.run(id, "passed")
	return id
}

func (e *uatEnv) run(cycle, status string) {
	e.t.Helper()
	item := cObj(cList(e.qa.do("GET", testCycles+"/"+cycle, nil, http.StatusOK)["items"])[0])["id"].(string)
	rn := e.tester.do("POST", "/api/v1/testing/items/"+item+"/runs", nil, http.StatusOK)["id"].(string)
	e.tester.do("PUT", "/api/v1/testing/runs/"+rn+"/steps/1", map[string]any{"status": status}, http.StatusOK)
	e.tester.do("POST", "/api/v1/testing/runs/"+rn+"/finish", map[string]any{}, http.StatusOK)
}

func (e *uatEnv) acceptance(u *user, cycle string) map[string]any {
	e.t.Helper()
	return cObj(u.do("GET", testCycles+"/"+cycle, nil, http.StatusOK)["acceptance"])
}

// refused chiede l'accettazione e pretende quel codice d'errore.
func (e *uatEnv) refused(u *user, cycle, code string, words ...string) {
	e.t.Helper()
	r := u.doRaw("POST", testCycles+"/"+cycle+"/acceptance", nil)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.testing."+code) {
		e.t.Fatalf("atteso %s: %d %s", code, r.status, r.body)
	}
	for _, w := range words {
		if !strings.Contains(r.body, w) {
			e.t.Fatalf("%s non dice «%s»: %s", code, w, r.body)
		}
	}
}

// signs: la persona trova il passo nella sua posta, sull'elemento indicato, legge il riepilogo e firma.
func (e *uatEnv) signs(u *user, element string) map[string]any {
	e.t.Helper()
	for _, it := range cList(u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"]) {
		m := cObj(it)
		if m["approval_subject"] != "test_acceptance" || m["element_key"] != element {
			continue
		}
		step := "/api/v1/approvals/steps/" + m["step_id"].(string)
		review := cObj(u.do("GET", step+"/signature", nil, http.StatusOK)["review"])
		u.do("POST", step+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
		return review
	}
	e.t.Fatalf("nessuna firma da mettere su %s", element)
	return nil
}

func (e *uatEnv) gate(version, change string) map[string]any {
	e.t.Helper()
	return e.admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": "ORD", "environment": "prod", "version": version, "change": change}, http.StatusOK)
}

func (e *uatEnv) requireUAT() {
	e.t.Helper()
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": false, "override_hours": 24, "rules": []any{
		map[string]any{"kind": "acceptance", "enabled": true, "level": "block", "params": map[string]any{}}}}, http.StatusOK)
}

func (e *uatEnv) names(element, role string, u *user) {
	e.t.Helper()
	e.admin.do("PUT", "/api/v1/elements/"+element+"/stakeholders/"+role, map[string]any{"reason": "prova", "member_id": u.member}, http.StatusOK)
}

// Un ciclo legato solo a un rilascio (applicazione e versione) si firma: la persona è il responsabile di business
// indicato sull'applicazione, e finché manca il ciclo dice chi manca e dove si indica.
func TestAcceptanceOfReleaseWithoutProject(t *testing.T) {
	e := newUATEnv(t)
	e.requireUAT()
	app := cObj(cList(e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"])[0])["key"].(string)

	loose := e.passedCycle(map[string]any{"name": "UAT senza consegna", "application": "ORD"})
	if a := e.acceptance(e.qa, loose); a["can_request"] != false || a["why"] != "context" {
		t.Fatalf("senza versione né change non si sa che cosa si consegna: %s", jsonString(a))
	}
	e.refused(e.qa, loose, "acceptance_context")

	id := e.passedCycle(map[string]any{"name": "UAT 1.0", "application": "ORD", "version": "1.0.0"})
	a := e.acceptance(e.qa, id)
	if a["why"] != "signer" || cObj(a["missing"])["role"] == "" || cObj(cObj(a["missing"])["application"])["key"] != app {
		t.Fatalf("chi manca e dove: %s", jsonString(a))
	}
	e.refused(e.qa, id, "acceptance_signer", "Ordini online", cObj(a["missing"])["role"].(string))
	if !strings.Contains(jsonString(e.admin.do("GET", "/api/v1/elements/"+app+"/roles", nil, http.StatusOK)["roles"]), `"business_owner"`) {
		t.Fatal("l'applicazione propone il ruolo che firma i test")
	}

	e.names(app, "business_owner", e.ref)
	a = e.acceptance(e.qa, id)
	if sg := cObj(a["signer"]); a["can_request"] != true || jsonString(sg["names"]) != `["ref"]` || sg["kind"] != "application" || cObj(sg["on"])["key"] != app {
		t.Fatalf("chi firmerà: %s", jsonString(a))
	}
	if g := e.gate("1.0.0", ""); g["result"] != "fail" {
		t.Fatalf("gate prima della firma: %s", jsonString(g))
	}
	// Chi non gestisce i test e non risponde dell'applicazione non la chiede; il responsabile dell'applicazione sì.
	e.pm.do("POST", testCycles+"/"+id+"/acceptance", nil, http.StatusForbidden)
	e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Il primo change porta i suoi ruoli", "class": "Normale"}, http.StatusCreated)
	e.names(app, "application_owner", e.pm)
	e.pm.do("POST", testCycles+"/"+id+"/acceptance", nil, http.StatusOK)
	review := e.signs(e.ref, app)
	if cObj(review["project"])["key"] != "" || cObj(cObj(review["cycle"])["application"])["title"] != "Ordini online" || len(cList(review["cases"])) != 1 {
		t.Fatalf("riepilogo da firmare: %s", jsonString(review))
	}
	if a := e.acceptance(e.qa, id); a["status"] != "signed" || a["signed_by"] != "ref" {
		t.Fatalf("ciclo firmato: %s", jsonString(a))
	}
	if g := e.gate("1.0.0", ""); g["result"] != "pass" || !strings.Contains(jsonString(g["reasons"]), "firmato da ref") {
		t.Fatalf("gate con la firma: %s", jsonString(g))
	}
	// La firma resta legata alla consegna, e decade se cambia un esito.
	e.qa.do("PUT", testCycles+"/"+id, map[string]any{"version": "1.0.1"}, http.StatusUnprocessableEntity)
	second := e.qa.do("POST", "/api/v1/testing/cases", map[string]any{"space": "WEB", "title": "Reso", "steps": []any{map[string]any{"action": "Fai", "expected": "Succede"}}}, http.StatusCreated)["key"]
	e.qa.do("POST", testCycles+"/"+id+"/items", map[string]any{"cases": []any{second}}, http.StatusOK)
	if a := e.acceptance(e.qa, id); a["status"] != "none" {
		t.Fatalf("la firma doveva decadere: %s", jsonString(a))
	}
	// Richiesta, firma e decadenza restano nella storia dell'applicazione, dove si è firmato.
	for _, f := range []string{"acceptance_requested", "acceptance_signed", "acceptance_decayed"} {
		var n int
		if err := testDB.Owner.QueryRow(t.Context(), `select count(*) from activities a join elements el on el.tenant_id = a.tenant_id and el.id = a.element_id
			where a.tenant_id = $1 and el.ref = $2 and a.field_key = $3`, e.tenantID, app, f).Scan(&n); err != nil || n != 1 {
			t.Fatalf("storia dell'applicazione, %s: %d %v", f, n, err)
		}
	}
}

// Un ciclo legato solo a un change: firma chi è indicato più vicino alla consegna, cioè la richiesta da cui il change
// nasce prima dell'applicazione toccata.
func TestAcceptanceOfChangeWithoutProject(t *testing.T) {
	e := newUATEnv(t)
	e.requireUAT()
	app := cObj(cList(e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"])[0])["key"].(string)
	chg := e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Nuovo listino", "class": "Normale"}, http.StatusCreated)["number"].(string)
	id := e.passedCycle(map[string]any{"name": "UAT del change", "change_number": chg})
	// Il change non tocca applicazioni e non nasce da una richiesta: si dice che cosa aggiungere.
	e.refused(e.qa, id, "acceptance_signer_nowhere")

	// L'applicazione toccata dal change basta, se ha il suo responsabile di business.
	e.admin.do("PUT", "/api/v1/changes/"+chg+"/applications", map[string]any{"add": []string{"ORD"}}, http.StatusOK)
	e.names(app, "business_owner", e.ref2)
	if sg := cObj(e.acceptance(e.qa, id)["signer"]); jsonString(sg["names"]) != `["ref2"]` || sg["kind"] != "application" {
		t.Fatalf("firma il responsabile dell'applicazione del change: %s", jsonString(sg))
	}
	// Con la richiesta di origine firma il suo responsabile di business.
	br := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Listino per i clienti"}, http.StatusCreated)["key"].(string)
	e.names(br, "business_owner", e.ref)
	if _, err := testDB.Owner.Exec(t.Context(), `update changes set request_source = 'manual', request_element_id = (select id from elements where tenant_id = $1 and ref = $2)
		where tenant_id = $1 and number = $3`, e.tenantID, br, chg); err != nil {
		t.Fatal(err)
	}
	if sg := cObj(e.acceptance(e.qa, id)["signer"]); jsonString(sg["names"]) != `["ref"]` || sg["kind"] != "request" || cObj(sg["on"])["key"] != br {
		t.Fatalf("firma il responsabile della richiesta: %s", jsonString(sg))
	}
	// Chi conduce il change può chiederla senza gestire i test.
	e.names(chg, "change_manager", e.pm)
	e.qa.do("PUT", testCycles+"/"+id, map[string]any{"application": "ORD", "version": "3.0.0"}, http.StatusOK)
	e.pm.do("POST", testCycles+"/"+id+"/acceptance", nil, http.StatusOK)
	e.signs(e.ref, br)
	if g := e.gate("3.0.0", chg); g["result"] != "pass" || !strings.Contains(jsonString(g["reasons"]), "firmato da ref") {
		t.Fatalf("gate del change: %s", jsonString(g))
	}
}

// Chi può solo firmare non chiede la firma a sé stesso: lo si dice prima, con chi la deve chiedere.
func TestAcceptanceSignerCannotAskHimself(t *testing.T) {
	e := newUATEnv(t)
	app := cObj(cList(e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"])[0])["key"].(string)
	id := e.passedCycle(map[string]any{"name": "UAT 1.0", "application": "ORD", "version": "1.0.0"})
	e.names(app, "business_owner", e.qa)
	e.refused(e.qa, id, "acceptance_self")
	if a := e.acceptance(e.admin, id); a["can_request"] != true {
		t.Fatalf("un'altra persona la può chiedere: %s", jsonString(a))
	}
}

// Un ciclo importato con i suoi esiti si firma come gli altri; senza esiti si dice che mancano. Del ciclo importato si
// indica solo che cosa si consegna: nome, date ed esiti restano quelli dello strumento.
func TestAcceptanceOfImportedCycle(t *testing.T) {
	e := newUATEnv(t)
	e.requireUAT()
	app := cObj(cList(e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"])[0])["key"].(string)
	e.names(app, "business_owner", e.ref)
	var id string
	if err := testDB.Owner.QueryRow(t.Context(), `insert into test_sets (tenant_id, id, origin, source_key, name, status) values ($1, gen_random_uuid(), 'import', 'alm-1', 'UAT di marzo', 'closed')
		returning id::text`, e.tenantID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	item := func(key, status string) {
		t.Helper()
		if _, err := testDB.Owner.Exec(t.Context(), `insert into test_set_items (tenant_id, id, test_set_id, source_key, test_key, test_name, status) values ($1, gen_random_uuid(), $2, $3, $3, $3, $4)
			on conflict (tenant_id, test_set_id, source_key) do update set status = excluded.status`, e.tenantID, id, key, status); err != nil {
			t.Fatal(err)
		}
	}
	item("ALM 1", "no_run")
	v := e.qa.do("GET", testCycles+"/"+id, nil, http.StatusOK)
	if c := cObj(v["can"]); c["edit"] != false || c["classify"] != true || v["acceptance"] != nil {
		t.Fatalf("ciclo importato senza tipo: %s", jsonString(v))
	}
	e.refused(e.qa, id, "acceptance_kind")
	for _, in := range []map[string]any{{"name": "Altro"}, {"status": "open"}, {"ends_on": "2026-12-31"}} {
		if r := e.qa.doRaw("PUT", testCycles+"/"+id, in); r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.testing.imported") {
			t.Fatalf("%v non si cambia: %d %s", in, r.status, r.body)
		}
	}
	e.tester.do("PUT", testCycles+"/"+id, map[string]any{"kind": "acceptance"}, http.StatusForbidden)
	e.qa.do("PUT", testCycles+"/"+id, map[string]any{"kind": "acceptance", "application": "ORD", "version": "2.0.0",
		"exit_criteria": map[string]any{"requirements_covered": false}}, http.StatusOK)
	e.refused(e.qa, id, "acceptance_results")
	item("ALM 1", "passed")
	item("ALM 2", "failed")
	e.refused(e.qa, id, "exit_not_met", "ALM 2")
	item("ALM 2", "passed")
	if g := e.gate("2.0.0", ""); g["result"] != "fail" || !strings.Contains(jsonString(g["reasons"]), "non firmato") {
		t.Fatalf("il gate vede il ciclo importato, non ancora firmato: %s", jsonString(g))
	}
	e.qa.do("POST", testCycles+"/"+id+"/acceptance", nil, http.StatusOK)
	e.signs(e.ref, app)
	if g := e.gate("2.0.0", ""); g["result"] != "pass" {
		t.Fatalf("gate con il ciclo importato firmato: %s", jsonString(g))
	}

	// Con un progetto firma, come sempre, il suo responsabile di business, e il progetto risulta accettato.
	pk := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale ordini", "template": "mixed"}, http.StatusCreated)["key"].(string)
	e.names(pk, "business_owner", e.ref2)
	if _, err := testDB.Owner.Exec(t.Context(), `update test_sets set acceptance_status = 'none' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	e.qa.do("PUT", testCycles+"/"+id, map[string]any{"project": pk}, http.StatusOK)
	e.qa.do("POST", testCycles+"/"+id+"/acceptance", nil, http.StatusOK)
	e.signs(e.ref2, pk)
	if e.admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": "acceptance_signed: sì", "element": pk}, http.StatusOK)["result"] != true {
		t.Fatal("la firma del ciclo importato vale per il progetto")
	}
}

// Quando la migrazione si riesegue: la consegna indicata a mano resta, un esito diverso fa decadere la firma, e una
// migrazione con firme non si annulla.
func TestSignedImportedCycleFollowsTheTool(t *testing.T) {
	fake := fakealm.New()
	fake.AddAPIKey("regia-client", "segreto-api-key-di-prova")
	now := time.Now()
	fakealm.Demo(fake, now)
	fakealm.DemoPlan(fake, now)
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	svc := almconn.New(almconn.Options{DB: needDB(t), Box: secretbox.Random(), AllowPrivate: true, Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), Timeout: 5 * time.Second})
	e := newTMEnvWith(t, "tmsig", svc)
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini online", "code": "ORD"}, http.StatusCreated)
	app := cObj(cList(e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"])[0])["key"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+app+"/stakeholders/business_owner", map[string]any{"reason": "prova", "member_id": e.viewer.member}, http.StatusOK)
	integ := e.admin.do("POST", "/api/v1/devsecops/alm/integrations", map[string]any{"name": "ALM", "base_url": srv.URL, "auth": "apikey", "client_id": "regia-client",
		"client_secret": "segreto-api-key-di-prova", "private_network": true, "projects": []any{map[string]any{"domain": "QUALITA", "project": "Ordini_online"}}}, http.StatusCreated)["id"]
	const imports = "/api/v1/testing/alm-imports"
	job := e.qa.do("POST", imports, map[string]any{"integration": integ, "project": "QUALITA/Ordini_online", "space": "WEB", "application": "ORD",
		"options": map[string]any{"runs": true}}, http.StatusAccepted)["id"].(string)
	wait := func() {
		t.Helper()
		for range 300 {
			switch v := e.qa.do("GET", imports+"/"+job, nil, http.StatusOK); v["status"] {
			case "queued", "running":
				time.Sleep(50 * time.Millisecond)
			case "done":
				return
			default:
				t.Fatalf("migrazione: %s", jsonString(v))
			}
		}
		t.Fatal("la migrazione non finisce")
	}
	wait()

	// Si firma un ciclo importato con i criteri larghi: qui contano solo gli esiti che cambiano dopo.
	cycle := ""
	for _, c := range cList(e.qa.do("GET", testCycles+"?status=closed", nil, http.StatusOK)["items"]) {
		if n, _ := cObj(cObj(c)["counts"])["passed"].(float64); n > 0 {
			cycle = cObj(c)["id"].(string)
		}
	}
	e.qa.do("PUT", testCycles+"/"+cycle, map[string]any{"kind": "acceptance", "version": "2.5.0", "change_number": "CHG-77", "exit_criteria": map[string]any{
		"min_executed_pct": 0, "max_failed": 100, "max_blocked": 100, "requirements_covered": false, "max_open_defects": map[string]any{"critical": 100, "high": 100}}}, http.StatusOK)
	sign := func() {
		t.Helper()
		e.qa.do("POST", testCycles+"/"+cycle+"/acceptance", nil, http.StatusOK)
		step := cObj(cList(e.viewer.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"])[0])["step_id"].(string)
		e.viewer.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	}
	state := func() (string, string, string) {
		v := e.qa.do("GET", testCycles+"/"+cycle, nil, http.StatusOK)
		return cObj(v["acceptance"])["status"].(string), v["version"].(string), v["change_number"].(string)
	}
	sign()
	e.qa.do("POST", imports+"/"+job+"/retry", nil, http.StatusOK)
	wait()
	if s, version, change := state(); s != "signed" || version != "2.5.0" || change != "CHG-77" {
		t.Fatalf("stessi esiti: la firma e la consegna restano: %s %s %s", s, version, change)
	}

	var instance, name string
	if err := testDB.Owner.QueryRow(t.Context(), `select i.source_key, s.name from test_set_items i join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id
		where s.id = $1 and i.status = 'passed' limit 1`, cycle).Scan(&instance, &name); err != nil {
		t.Fatal(err)
	}
	almID := instance[strings.LastIndex(instance, "/")+1:]
	for _, it := range fake.List("QUALITA", "Ordini_online", "test-instances") {
		if it["id"] == almID {
			it["status"] = "Failed"
			fake.Put("QUALITA", "Ordini_online", "test-instances", it)
		}
	}
	e.qa.do("POST", imports+"/"+job+"/retry", nil, http.StatusOK)
	wait()
	if s, version, change := state(); s != "none" || version != "2.5.0" || change != "CHG-77" {
		t.Fatalf("un esito cambiato in «%s» fa decadere la firma: %s %s %s", name, s, version, change)
	}
	if r := e.qa.doRaw("POST", imports+"/"+job+"/rollback", nil); r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.testing.import_accepted") {
		t.Fatalf("una migrazione con firme non si annulla: %d %s", r.status, r.body)
	}
}
