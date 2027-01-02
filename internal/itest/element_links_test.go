//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type linksEnv struct {
	*todoEnv
	t     *testing.T
	admin *user
}

func newLinksEnv(t *testing.T) *linksEnv {
	e := newTodoEnv(t)
	return &linksEnv{todoEnv: e, t: t, admin: e.users["admin"]}
}

func (e *linksEnv) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := needDB(e.t).Owner.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *linksEnv) text(q string, args ...any) string {
	e.t.Helper()
	var s string
	if err := needDB(e.t).Owner.QueryRow(context.Background(), q, args...).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *linksEnv) modules(on bool, keys ...string) {
	e.t.Helper()
	m := map[string]any{}
	for _, k := range keys {
		m[k] = on
	}
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": m}, http.StatusOK)
}

func (e *linksEnv) move(id string, want int, to ...string) map[string]any {
	e.t.Helper()
	var out map[string]any
	for _, s := range to {
		out = e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": s}, want)
	}
	return out
}

// renamed riscrive una definizione con un altro nome per una fase, negli eventi e dovunque sia citata da sola.
func renamed(t *testing.T, def map[string]any, from, to string) map[string]any {
	t.Helper()
	raw, err := json.Marshal(def)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.NewReplacer(`"`+from+`"`, `"`+to+`"`, `:`+from+`"`, `:`+to+`"`).Replace(string(raw))
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *linksEnv) definition(proc string) map[string]any {
	e.t.Helper()
	return e.admin.do("GET", "/api/v1/processes/"+proc, nil, http.StatusOK)["current"].(map[string]any)
}

// approvedRequest porta una richiesta fino all'approvazione dello sponsor.
func (e *linksEnv) approvedRequest(title string) (id, key string) {
	e.t.Helper()
	spo := e.users["spo"]
	br := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "description": "prova", "sponsor_id": spo.member, "estimate_high_cents": 800_000}, http.StatusCreated)
	id, key = br["id"].(string), br["key"].(string)
	budgetApprovato(e.t, id)
	e.move(id, http.StatusOK, "Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione")
	for _, it := range spo.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["element_key"] == key {
			spo.do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
		}
	}
	return id, key
}

// Un modulo spento non agisce sugli altri: con i progetti spenti la richiesta approvata non ne fa nascere
// uno che nessuno può aprire, le azioni del processo che lo creerebbero non fanno nulla e un controllo sui
// progetti della richiesta, che non si potrebbe mai superare, non la ferma. Riacceso, tutto torna a valere.
func TestDisabledModuleStaysOut(t *testing.T) {
	e := newLinksEnv(t)
	def := e.definition("demand_standard")
	def["gates"] = append(def["gates"].([]any), map[string]any{"key": "partito", "name": "Il progetto è partito", "condition": "started_projects: >=1", "message": "il progetto non è partito"})
	for _, tr := range def["transitions"].([]any) {
		if m := tr.(map[string]any); m["to"] == "In esecuzione" {
			gates, _ := m["gates"].([]any)
			m["gates"] = append(gates, "partito")
		}
	}
	rules, _ := def["rules"].([]any)
	def["rules"] = append(rules, map[string]any{"key": "crea", "name": "Nasce il progetto", "on": "enter:Pianificazione", "actions": []any{map[string]any{"kind": "create_project"}}})
	e.admin.do("PUT", "/api/v1/processes/demand_standard/draft", map[string]any{"definition": def, "notes": "prova"}, http.StatusOK)
	e.admin.do("POST", "/api/v1/processes/demand_standard/publish", map[string]any{"notes": "prova"}, http.StatusOK)

	e.modules(false, "projects")
	id, key := e.approvedRequest("Senza progetti")
	if s := state(t, e.admin, key); s != "Pianificazione" {
		t.Fatalf("stato dopo l'approvazione: %s", s)
	}
	if n := e.count(`select count(*) from project_requests where request_id::text = $1`, id); n != 0 {
		t.Fatalf("progetti spenti: ne sono nati %d", n)
	}
	e.move(id, http.StatusOK, "In esecuzione")
	for _, it := range e.admin.do("GET", "/api/v1/element-links", nil, http.StatusOK)["items"].([]any) {
		if it.(map[string]any)["key"] == nil {
			t.Fatalf("legame senza chiave: %v", it)
		}
		if m := it.(map[string]any); m["from"] == "project" || m["to"] == "project" {
			t.Errorf("un legame dei progetti si vede a modulo spento: %v", m["key"])
		}
	}

	e.modules(true, "projects")
	id2, key2 := e.approvedRequest("Con i progetti")
	if n := e.count(`select count(*) from project_requests where request_id::text = $1`, id2); n != 1 {
		t.Fatalf("progetti accesi: attesi 1, trovati %d", n)
	}
	blocked := e.move(id2, http.StatusUnprocessableEntity, "In esecuzione")
	if !strings.Contains(blocked["detail"].(string), "il progetto non è partito") {
		t.Fatalf("con i progetti accesi il controllo torna a valere (%s): %v", key2, blocked)
	}
}

// Rinominare una fase e toglierne un'altra non stacca ciò che le citava: regole dei dati, blocchi,
// approvazioni, avvisi e impostazioni seguono il nome nuovo, e le richieste ferme lì passano alla fase giusta.
func TestPhaseChangesCarryReferences(t *testing.T) {
	e := newLinksEnv(t)
	admin := e.admin
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "codice_prova", "name": "Codice", "data_type": "string"}, http.StatusCreated)
	admin.do("POST", "/api/v1/processes/demand_standard/changes", map[string]any{
		"fields": []any{map[string]any{"key": "codice_prova", "rules": map[string]any{"required_from": "Approvazione", "editable_until": "Prioritizzazione"}}},
		"locks":  map[string]any{"estimate_max": "Triage"},
		"links":  []any{map[string]any{"key": "project_started_moves_request", "enabled": true, "to_phase": "Approvazione"}},
	}, http.StatusNoContent)
	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Ferma in triage", "sponsor_id": e.users["spo"].member}, http.StatusCreated)
	id, key := br["id"].(string), br["key"].(string)
	e.move(id, http.StatusOK, "Inviata", "Triage")

	// «Approvazione» diventa «Decisione»; «Triage» si toglie e i suoi elementi vanno in «Valutazione».
	def := e.definition("demand_standard")
	raw := func(name string) string {
		if name == "Approvazione" {
			return "Decisione"
		}
		return name
	}
	phases := []any{}
	for _, p := range def["phases"].([]any) {
		m := p.(map[string]any)
		if m["name"] == "Triage" {
			continue
		}
		m["name"] = raw(m["name"].(string))
		phases = append(phases, m)
	}
	def["phases"] = phases
	trs := []any{}
	for _, tr := range def["transitions"].([]any) {
		m := tr.(map[string]any)
		from := []any{}
		for _, f := range m["from"].([]any) {
			if f == "Triage" {
				if m["to"] != "Valutazione" {
					continue
				}
				f = "Inviata"
			}
			if f = raw(f.(string)); !slices.Contains(from, f) {
				from = append(from, f)
			}
		}
		if m["to"] == "Triage" || len(from) == 0 {
			continue
		}
		m["from"], m["to"] = from, raw(m["to"].(string))
		trs = append(trs, m)
	}
	def["transitions"] = trs
	if rules, ok := def["rules"].([]any); ok {
		for _, r := range rules {
			m := r.(map[string]any)
			m["on"] = strings.ReplaceAll(strings.ReplaceAll(m["on"].(string), ":Approvazione", ":Decisione"), ":Triage", ":Valutazione")
		}
	}
	changes := map[string]any{"phase_map": map[string]any{"Approvazione": "Decisione", "Triage": "Valutazione"},
		"fields": []any{map[string]any{"new": map[string]any{"key": "nato_ora", "name": "Nato ora", "data_type": "string"}, "rules": map[string]any{"required_from": "Decisione"}}}}
	saved := admin.do("PUT", "/api/v1/processes/demand_standard/draft", map[string]any{"definition": def, "notes": "nomi nuovi", "changes": changes}, http.StatusOK)
	if saved["draft_changes"] == nil {
		t.Fatal("la bozza deve ricordare le modifiche che la accompagnano")
	}
	if ps, _ := saved["draft_problems"].([]any); slices.ContainsFunc(ps, func(p any) bool { return p.(map[string]any)["level"] == "error" }) {
		t.Fatalf("la politica di approvazione segue il nome nuovo, la bozza non ha errori: %v", ps)
	}
	if n := e.count(`select count(*) from field_defs where tenant_id = $1 and key = 'nato_ora'`, e.ten.TenantID); n != 0 {
		t.Fatal("il dato nuovo nasce solo quando la bozza entra in vigore")
	}
	admin.do("POST", "/api/v1/processes/demand_standard/publish", map[string]any{"notes": "nomi nuovi"}, http.StatusOK)

	if s := state(t, admin, key); s != "Valutazione" {
		t.Errorf("la richiesta ferma nella fase tolta: %s", s)
	}
	for what, c := range map[string][2]string{
		"obbligatorio da":          {`select tf.required_from from type_fields tf join field_defs f on f.id = tf.field_id where tf.tenant_id = $1 and f.key = 'codice_prova'`, "Decisione"},
		"obbligatorio del nuovo":   {`select tf.required_from from type_fields tf join field_defs f on f.id = tf.field_id where tf.tenant_id = $1 and f.key = 'nato_ora'`, "Decisione"},
		"blocco del dato di base":  {`select editable_until from type_data_locks where tenant_id = $1 and data_key = 'estimate_max'`, "Valutazione"},
		"fase d'arrivo del legame": {`select to_phase from element_links where tenant_id = $1 and key = 'project_started_moves_request'`, "Decisione"},
		"politica di approvazione": {`select string_agg(distinct p.stage, ',') from approval_policies p join element_types t on t.id = p.type_id where p.tenant_id = $1 and t.key = 'business_request' and p.stage in ('Approvazione', 'Decisione')`, "Decisione"},
	} {
		if got := e.text(c[0], e.ten.TenantID); got != c[1] {
			t.Errorf("%s: %q, atteso %q", what, got, c[1])
		}
	}
}

// I legami che l'organizzazione accende: il progetto aspetta i work package, e si dice perché.
func TestProjectWaitsWorkPackages(t *testing.T) {
	e := newLinksEnv(t)
	admin := e.admin
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Con le parti", "template": "waterfall"}, http.StatusCreated)
	pid, pk := pj["id"].(string), pj["key"].(string)
	wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Parte", "delivery_mode": "waterfall"}, http.StatusCreated)
	e.move(pid, http.StatusOK, "In esecuzione", "In chiusura")
	link := func(l map[string]any, want int) {
		t.Helper()
		l["key"] = "project_waits_work_packages"
		admin.do("POST", "/api/v1/processes/project_standard/changes", map[string]any{"links": []any{l}}, want)
	}
	link(map[string]any{"enabled": true, "to_phase": "Fase inventata"}, http.StatusUnprocessableEntity)
	link(map[string]any{"enabled": true}, http.StatusNoContent)
	blocked := e.move(pid, http.StatusUnprocessableEntity, "Chiuso")
	if !strings.Contains(blocked["detail"].(string), "Completato") {
		t.Fatalf("il blocco dice a quale fase devono arrivare i work package: %v", blocked)
	}
	wid, _ := wp["id"].(string)
	e.move(wid, http.StatusOK, "In corso", "Completato")
	e.move(pid, http.StatusOK, "Chiuso")

	e.users["pm"].do("POST", "/api/v1/processes/project_standard/changes", map[string]any{"links": []any{}}, http.StatusForbidden)
	link(map[string]any{"key": "x", "enabled": true, "from_phase": ""}, http.StatusNoContent)
	admin.do("POST", "/api/v1/processes/project_standard/changes", map[string]any{"links": []any{map[string]any{"key": "project_creates_work_packages", "enabled": false}}}, http.StatusUnprocessableEntity)
}

// La pagina dei legami dice la fase in cui il progetto nasce davvero: quella iniziale del processo, anche se è stata
// aggiunta dopo le altre e nell'elenco delle fasi viene per ultima.
func TestLinkShowsBirthPhase(t *testing.T) {
	e := newLinksEnv(t)
	born := func() string {
		t.Helper()
		for _, l := range e.admin.do("GET", "/api/v1/element-links", nil, http.StatusOK)["items"].([]any) {
			if m := l.(map[string]any); m["kind"] == "create" && m["to"] == "project" {
				return m["to_default"].(string)
			}
		}
		t.Fatal("manca il legame che fa nascere il progetto")
		return ""
	}
	def := e.definition("project_standard")
	if got := born(); got != def["initial"] {
		t.Fatalf("il progetto nasce in %v, la pagina dice %q", def["initial"], got)
	}
	def["phases"] = append(def["phases"].([]any), map[string]any{"name": "Avvio", "category": "todo"})
	def["transitions"] = append(def["transitions"].([]any), map[string]any{"from": []any{"Avvio"}, "to": def["initial"], "label": "Comincia"})
	def["initial"] = "Avvio"
	e.admin.do("PUT", "/api/v1/processes/project_standard/draft", map[string]any{"definition": def}, http.StatusOK)
	e.admin.do("POST", "/api/v1/processes/project_standard/publish", map[string]any{"notes": "nasce prima"}, http.StatusOK)
	if got := born(); got != "Avvio" {
		t.Fatalf("dopo la modifica il progetto nasce in Avvio, la pagina dice %q", got)
	}
}

// Un modulo spento non lascia tracce nel lavoro di tutti i giorni: i suoi elementi non si aprono e non
// compaiono in «Da fare». Riacceso, tornano com'erano.
func TestDisabledModuleLeavesDailyWork(t *testing.T) {
	e := newLinksEnv(t)
	ref := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Si spegne", "description": "prova"}, http.StatusCreated)["key"].(string)
	e.admin.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)
	e.modules(false, "demand")
	out := e.admin.do("GET", "/api/v1/elements/"+ref, nil, http.StatusNotFound)
	if out["code"] != "module.disabled" {
		t.Fatalf("elemento di un modulo spento: %v", out)
	}
	if body := fmt.Sprint(e.admin.do("GET", "/api/v1/todo", nil, http.StatusOK)); strings.Contains(body, ref) {
		t.Fatalf("«Da fare» propone la richiesta %s a modulo spento", ref)
	}
	e.modules(true, "demand")
	e.admin.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)
}

// Una fase rinominata resta la stessa per il programma, e quelle che il programma cerca per nome non si toccano.
func TestRenamedPhaseKeepsItsMeaning(t *testing.T) {
	e := newLinksEnv(t)
	def := e.definition("work_package_standard")
	check := e.admin.do("POST", "/api/v1/processes/work_package_standard/check", map[string]any{"definition": def}, http.StatusOK)
	if _, ok := check["problems"].([]any); !ok {
		t.Fatalf("senza problemi l'elenco è vuoto, non assente: %v", check)
	}
	def = renamed(t, def, "Accettato", "Preso in carico")
	e.admin.do("PUT", "/api/v1/processes/work_package_standard/draft",
		map[string]any{"definition": def, "changes": map[string]any{"phase_map": map[string]any{"Accettato": "Preso in carico"}}}, http.StatusOK)
	e.admin.do("POST", "/api/v1/processes/work_package_standard/publish", map[string]any{"notes": "prova"}, http.StatusOK)
	found := false
	for _, p := range e.definition("work_package_standard")["phases"].([]any) {
		if m := p.(map[string]any); m["name"] == "Preso in carico" {
			found = m["meaning"] == "accepted"
		}
	}
	if !found {
		t.Fatal("la fase rinominata ha perso il suo significato")
	}

	def = e.definition("deliverable_standard")
	def = renamed(t, def, "Accettato", "Approvato")
	e.admin.do("PUT", "/api/v1/processes/deliverable_standard/draft",
		map[string]any{"definition": def, "changes": map[string]any{"phase_map": map[string]any{"Accettato": "Approvato"}}}, http.StatusUnprocessableEntity)
}
