//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Cancello di fase senza firma: l'organizzazione sceglie in «Chi approva» che non serva nessuna firma, e il cancello
// si apre da solo quando i documenti richiesti fino a quella fase sono approvati.

// autoGateEnv è un'organizzazione con un piano documentale e un progetto a cascata con cinque cancelli.
type autoGateEnv struct {
	*todoEnv
	policy string // la politica «Cancello di fase»
	key    string // il progetto
	id     string
	phases map[string]string // nome → id
}

func newAutoGateEnv(t *testing.T, rows ...map[string]any) *autoGateEnv {
	t.Helper()
	e := &autoGateEnv{todoEnv: newTodoEnv(t), phases: map[string]string{}}
	admin := e.users["admin"]
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	admin.do("POST", "/api/v1/fields", map[string]any{"key": "extra_doc", "name": "Serve il disegno", "data_type": "string"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/fields/extra_doc/types/project", map[string]any{}, http.StatusOK)
	admin.do("PUT", "/api/v1/projects/document-plan", map[string]any{
		"settings": map[string]any{"space_key": "DOC", "gate_mode": "block"}, "rows": rows}, http.StatusOK)
	for _, it := range admin.do("GET", "/api/v1/approval-policies?area=project_gate", nil, http.StatusOK)["items"].([]any) {
		e.policy = it.(map[string]any)["id"].(string)
	}
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale clienti", "template": "waterfall"}, http.StatusCreated)
	e.key, e.id = pj["key"].(string), pj["id"].(string)
	for role, who := range map[string]string{"project_manager": "pm", "business_owner": "req", "sponsor": "spo"} {
		admin.do("PUT", "/api/v1/elements/"+e.key+"/stakeholders/"+role, map[string]any{"reason": "prova", "member_id": e.users[who].member}, http.StatusOK)
	}
	for _, p := range e.plan() {
		e.phases[p["name"].(string)] = p["id"].(string)
	}
	return e
}

// plan restituisce le fasi del piano.
func (e *autoGateEnv) plan() []map[string]any {
	e.t.Helper()
	out := []map[string]any{}
	for _, p := range e.users["pm"].do("GET", "/api/v1/projects/"+e.key+"/plan", nil, http.StatusOK)["phases"].([]any) {
		out = append(out, p.(map[string]any))
	}
	return out
}

func (e *autoGateEnv) phase(name string) map[string]any {
	e.t.Helper()
	for _, p := range e.plan() {
		if p["name"] == name {
			return p
		}
	}
	e.t.Fatalf("fase %q assente", name)
	return nil
}

// waits dice che cosa aspetta il cancello senza firma della fase («» se non è un cancello senza firma chiuso).
func (e *autoGateEnv) waits(name string) string {
	e.t.Helper()
	g, _ := e.phase(name)["auto_gate"].(map[string]any)
	if g == nil {
		return ""
	}
	return g["waits"].(string)
}

// setRules salva le regole dei cancelli di fase.
func (e *autoGateEnv) setRules(rules ...map[string]any) {
	e.t.Helper()
	admin := e.users["admin"]
	det := admin.do("GET", "/api/v1/approval-policies/"+e.policy, nil, http.StatusOK)
	admin.do("PUT", "/api/v1/approval-policies/"+e.policy, map[string]any{"version": det["version"], "rules": map[string]any{
		"outcomes": det["rules"].(map[string]any)["outcomes"], "rules": rules}}, http.StatusOK)
}

// approve scrive e fa approvare la pagina di un documento del piano.
func (e *autoGateEnv) approve(row string) {
	e.t.Helper()
	page := e.document(row)["page_key"].(string)
	author := e.users["req"]
	pg := author.do("GET", "/api/v1/kb/pages/"+page, nil, http.StatusOK)["page"].(map[string]any)
	author.do("PUT", "/api/v1/kb/pages/"+page, map[string]any{"body": "Testo del documento.", "note": "Stesura", "base_version": pg["version"]}, http.StatusOK)
	author.do("POST", "/api/v1/elements/"+pg["id"].(string)+"/transitions", map[string]any{"to": "In revisione"}, http.StatusOK)
	// Chi ha un passo aperto sulla pagina lo approva, finché il documento non è accettato.
	for range 3 {
		for _, who := range []string{"pm", "spo", "admin"} {
			for _, x := range e.users[who].do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
				if m := x.(map[string]any); m["element_key"] == page {
					e.users[who].do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
				}
			}
		}
		if e.document(row)["status"] == "accepted" {
			return
		}
	}
	e.t.Fatalf("il documento %s non è stato approvato: %v", row, e.document(row))
}

func (e *autoGateEnv) document(row string) map[string]any {
	e.t.Helper()
	for _, it := range e.users["admin"].do("GET", "/api/v1/projects/"+e.key+"/document-plan", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["row_key"] == row {
			return m
		}
	}
	e.t.Fatalf("documento %q assente", row)
	return nil
}

func (e *autoGateEnv) workPackage(title, phase string) map[string]any {
	e.t.Helper()
	return e.users["admin"].do("POST", "/api/v1/projects/"+e.key+"/items", map[string]any{"kind": "work_package", "title": title,
		"delivery_mode": "waterfall", "phase_id": e.phases[phase]}, http.StatusCreated)
}

// opened conta gli eventi «il cancello si è aperto da solo» della fase, con il loro perché.
func (e *autoGateEnv) opened(phase string) (reason string, n int) {
	e.t.Helper()
	e.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `select coalesce(max(added->>'reason'), ''), count(*) from activities
			where element_id = $1 and kind = 'plan' and field_key = 'gate_opened' and added->>'phase' = $2`, e.id, phase).Scan(&reason, &n)
	})
	return reason, n
}

var (
	signed    = map[string]any{"when": map[string]any{}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"role": "sponsor"}}}}}
	automatic = map[string]any{"when": map[string]any{}, "steps": []any{}, "automatic": true}
)

func TestAutomaticPhaseGate(t *testing.T) {
	e := newAutoGateEnv(t,
		map[string]any{"key": "analysis", "name": "Analisi dei requisiti", "phase": "Analisi", "author_role": "business_owner", "reviewer_role": "project_manager", "approver_role": "sponsor"},
		map[string]any{"key": "design", "name": "Disegno tecnico", "phase": "Disegno", "author_role": "business_owner"})
	admin, pm := e.users["admin"], e.users["pm"]

	// --- La scelta è esplicita: una regola vuota resta un errore, e vale solo per i cancelli di fase ------------
	det := admin.do("GET", "/api/v1/approval-policies/"+e.policy, nil, http.StatusOK)
	refused := func(url string, version any, rule map[string]any) string {
		t.Helper()
		r := admin.do("PUT", url, map[string]any{"version": version, "rules": map[string]any{
			"outcomes": map[string]any{"approve": "", "reject": "", "defer": ""}, "rules": []any{rule}}}, http.StatusUnprocessableEntity)
		return r["code"].(string)
	}
	url := "/api/v1/approval-policies/" + e.policy
	if c := refused(url, det["version"], map[string]any{"when": map[string]any{}, "steps": []any{}}); c != "validation.who_approves.no_steps" {
		t.Fatalf("regola lasciata vuota: %s", c)
	}
	if c := refused(url, det["version"], map[string]any{"when": map[string]any{}, "steps": signed["steps"], "automatic": true}); c != "validation.who_approves.automatic_steps" {
		t.Fatalf("nessuna firma insieme a una firma: %s", c)
	}
	for _, it := range admin.do("GET", "/api/v1/approval-policies?area=change_request", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if c := refused("/api/v1/approval-policies/"+m["id"].(string), m["version"], automatic); c != "validation.who_approves.automatic_area" {
			t.Fatalf("nessuna firma su una change request: %s", c)
		}
	}
	e.setRules(signed)
	pv := admin.do("POST", url+"/preview", map[string]any{"rules": map[string]any{"outcomes": map[string]any{}, "rules": []any{automatic}}}, http.StatusOK)
	if s := fmt.Sprint(pv["changes"]); !strings.Contains(s, "signature_dropped") {
		t.Fatalf("l'anteprima dice che non serve più la firma: %s", s)
	}
	e.setRules(automatic)

	// --- Il cancello dice che cosa manca, e non si chiede ------------------------------------------------------
	gate := e.phase("Analisi")
	missing := gate["auto_gate"].(map[string]any)["missing"].([]any)
	if e.waits("Analisi") != "documents" || len(missing) != 1 || missing[0].(map[string]any)["name"] != "Analisi dei requisiti" ||
		missing[0].(map[string]any)["page_key"] == "" || gate["route"].(map[string]any)["automatic"] != true {
		t.Fatalf("il cancello dice quali documenti mancano: %v", gate)
	}
	if w := e.waits("Disegno"); w != "previous" {
		t.Fatalf("il secondo cancello aspetta il primo: %q", w)
	}
	ask := "/api/v1/plan-phases/" + e.phases["Analisi"] + "/gate"
	if r := pm.do("POST", ask, nil, http.StatusUnprocessableEntity); r["code"] != "validation.projects.gate_docs_missing" {
		t.Fatalf("controllato adesso, il cancello resta chiuso: %v", r)
	}
	waiver := strings.Replace(ask, "/gate", "/waiver", 1)
	if r := pm.do("POST", waiver, map[string]any{"reason": "Abbiamo fretta"}, http.StatusUnprocessableEntity); r["code"] != "validation.projects.gate_automatic_waiver" {
		t.Fatalf("senza firmatari non c'è una deroga da firmare: %v", r)
	}
	next := e.workPackage("Disegno dei servizi", "Disegno")
	blocked := func() string {
		return fmt.Sprint(admin.do("GET", "/api/v1/elements/"+next["key"].(string), nil, http.StatusOK)["transitions"])
	}
	if s := blocked(); !strings.Contains(s, "si apre da solo quando sono approvati: Analisi dei requisiti") {
		t.Fatalf("la parte ferma dice che cosa manca: %s", s)
	}
	if h := pm.do("GET", "/api/v1/projects/"+e.key+"/held-parts", nil, http.StatusOK); h["automatic"] != true || h["can_ask"] != false {
		t.Fatalf("non c'è un'approvazione da chiedere: %v", h)
	}

	// --- Approvato l'ultimo documento, il cancello si apre da solo ---------------------------------------------
	e.approve("analysis")
	gate = e.phase("Analisi")
	if gate["gate_status"] != "approved" || gate["gate_opened_alone"] != true || gate["gate_decided_at"] == nil || gate["gate_request_id"] != nil {
		t.Fatalf("approvato il documento il cancello è aperto: %v", gate)
	}
	if reason, n := e.opened("Analisi"); reason != "documents" || n != 1 {
		t.Fatalf("la storia del progetto dice perché si è aperto: %q, %d", reason, n)
	}
	var audited, requests int
	if err := needDB(t).Owner.QueryRow(context.Background(), `select (select count(*) from audit_log where action = 'plan.gate.open' and entity_id::text = $1),
			(select count(*) from approval_requests where element_id = $2 and subject = 'phase_gate')`, e.phases["Analisi"], e.id).Scan(&audited, &requests); err != nil {
		t.Fatal(err)
	}
	if audited != 1 || requests != 0 {
		t.Fatalf("registro: %d, richieste di firma: %d", audited, requests)
	}
	told := fmt.Sprint(pm.do("GET", "/api/v1/notifications", nil, http.StatusOK))
	if !strings.Contains(told, "Il cancello della fase «Analisi»") || !strings.Contains(told, "tutti i documenti richiesti sono approvati") {
		t.Fatalf("il project manager lo sa: %s", told)
	}
	if s := blocked(); strings.Contains(s, "phase_gate") {
		t.Fatalf("la fase dopo può partire: %s", s)
	}

	// --- Un documento senza approvatore: basta che l'autore lo completi, anche a lavoro in corso ----------------
	if w := e.waits("Disegno"); w != "documents" {
		t.Fatalf("il secondo cancello aspetta il suo documento: %q", w)
	}
	doc := e.document("design")
	req := e.users["req"]
	page := req.do("GET", "/api/v1/kb/pages/"+doc["page_key"].(string), nil, http.StatusOK)["page"].(map[string]any)
	req.do("PUT", "/api/v1/kb/pages/"+doc["page_key"].(string), map[string]any{"body": "Disegno.", "note": "Testo", "base_version": page["version"]}, http.StatusOK)
	req.do("POST", "/api/v1/deliverables/"+doc["id"].(string)+"/complete", nil, http.StatusOK)
	if s := e.phase("Disegno")["gate_status"]; s != "approved" {
		t.Fatalf("completato il documento il secondo cancello è aperto: %v", s)
	}

	// --- Una fase senza documenti: conta il lavoro; senza lavoro decide una persona ------------------------------
	if w := e.waits("Sviluppo"); w != "check" {
		t.Fatalf("una fase vuota non si apre da sola: %q", w)
	}
	work := e.workPackage("Sviluppo dei servizi", "Sviluppo")
	dev := "/api/v1/plan-phases/" + e.phases["Sviluppo"] + "/gate"
	if r := pm.do("POST", dev, nil, http.StatusUnprocessableEntity); r["code"] != "validation.projects.gate_work_open" || e.waits("Sviluppo") != "work" {
		t.Fatalf("con il lavoro aperto il cancello aspetta: %v", r)
	}
	for _, to := range []string{"In corso", "Completato"} {
		admin.do("POST", "/api/v1/elements/"+work["id"].(string)+"/transitions", map[string]any{"to": to, "comment": "Fatto."}, http.StatusOK)
	}
	if reason, _ := e.opened("Sviluppo"); reason != "work" || e.phase("Sviluppo")["gate_status"] != "approved" {
		t.Fatalf("finito il lavoro il cancello si apre: %q", reason)
	}
	if s := e.phase("Test")["gate_status"]; s != "open" {
		t.Fatalf("la fase dopo, vuota, resta chiusa: %v", s)
	}
	pm.do("POST", "/api/v1/plan-phases/"+e.phases["Test"]+"/gate", nil, http.StatusOK)
	if reason, _ := e.opened("Test"); reason != "check" {
		t.Fatalf("«Controlla ora» apre la fase vuota: %q", reason)
	}
}

// La scelta arriva a progetto già in corso: i cancelli pronti si aprono al controllo periodico, quello respinto lo
// apre una persona, e un documento non più richiesto non tiene chiuso niente.
func TestAutomaticGateOnRunningProject(t *testing.T) {
	e := newAutoGateEnv(t,
		map[string]any{"key": "analysis", "name": "Analisi dei requisiti", "phase": "Analisi", "author_role": "business_owner", "reviewer_role": "project_manager", "approver_role": "sponsor"},
		map[string]any{"key": "design", "name": "Disegno tecnico", "condition": "extra_doc: serve", "phase": "Disegno", "author_role": "business_owner", "reviewer_role": "project_manager", "approver_role": "sponsor"})
	admin, pm, spo := e.users["admin"], e.users["pm"], e.users["spo"]
	setExtra := func(v any) {
		t.Helper()
		el := admin.do("GET", "/api/v1/elements/"+e.key, nil, http.StatusOK)["element"].(map[string]any)
		admin.do("PATCH", "/api/v1/elements/"+e.id, map[string]any{"version": el["version"], "fields": map[string]any{"extra_doc": v}}, http.StatusOK)
	}
	sweep := func() int {
		t.Helper()
		if _, err := e.api.Projects.CheckAutomaticGates(context.Background(), needDB(t)); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range e.plan() {
			if p["gate_opened_alone"] == true {
				n++
			}
		}
		return n
	}
	setExtra("serve")
	e.setRules(signed)
	e.approve("analysis")
	if s := e.phase("Analisi")["gate_status"]; s != "open" || sweep() != 0 {
		t.Fatalf("con la firma il cancello aspetta di essere chiesto: %v", s)
	}

	e.setRules(automatic)
	if w := e.waits("Analisi"); w != "nothing" {
		t.Fatalf("il cancello è pronto: %q", w)
	}
	if n := sweep(); n != 1 || e.phase("Analisi")["gate_status"] != "approved" {
		t.Fatalf("il controllo periodico apre il cancello pronto e solo quello: %d", n)
	}

	// Il documento della seconda fase non serve più: il piano si ricalcola e il cancello resta solo con il lavoro.
	wp := e.workPackage("Disegno dei servizi", "Disegno")
	for _, to := range []string{"In corso", "Completato"} {
		admin.do("POST", "/api/v1/elements/"+wp["id"].(string)+"/transitions", map[string]any{"to": to, "comment": "Fatto."}, http.StatusOK)
	}
	if w := e.waits("Disegno"); w != "documents" {
		t.Fatalf("a lavoro finito manca ancora il documento: %q", w)
	}
	setExtra("nessuno")
	if s := e.phase("Disegno")["gate_status"]; s != "approved" {
		t.Fatalf("tolto il documento il cancello si apre: %v", s)
	}

	// Respinto con la firma, poi la regola cambia: lo apre chi guida il progetto, non il controllo periodico.
	e.setRules(signed)
	dev := "/api/v1/plan-phases/" + e.phases["Sviluppo"] + "/gate"
	pm.do("POST", dev, nil, http.StatusOK)
	for _, x := range spo.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := x.(map[string]any); m["element_key"] == e.key {
			spo.do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": "rejected", "comment": "Non ancora"}, http.StatusNoContent)
		}
	}
	e.setRules(automatic)
	sweep()
	if s := e.phase("Sviluppo")["gate_status"]; s != "rejected" {
		t.Fatalf("una decisione presa da una persona non si cancella da sola: %v", s)
	}
	if it := e.find("pm", "stalled", e.key); it == nil || it["note"] != "to_check" {
		t.Fatalf("«Da fare» manda a controllare il cancello, non a chiedere un'approvazione: %v", it)
	}
	pm.do("POST", dev, nil, http.StatusOK)
	if p := e.phase("Sviluppo"); p["gate_status"] != "approved" || p["gate_opened_alone"] != true {
		t.Fatalf("«Controlla ora» apre il cancello respinto: %v", p)
	}
}

// Un cancello solo prima dello sviluppo: i documenti delle fasi senza cancello li controlla lui, e si apre quando sono
// a posto anche se la sua fase non ne chiede di propri.
func TestAutomaticGateCountsEarlierPhases(t *testing.T) {
	e := newAutoGateEnv(t, map[string]any{"key": "analysis", "name": "Analisi dei requisiti", "phase": "Analisi", "author_role": "business_owner",
		"reviewer_role": "project_manager", "approver_role": "sponsor"})
	// Il modello di piano di quest'organizzazione non vuole un cancello sulla prima fase.
	if _, err := needDB(t).Owner.Exec(context.Background(), `update plan_phases set gate_enabled = false where id::text = $1`, e.phases["Analisi"]); err != nil {
		t.Fatal(err)
	}
	e.setRules(automatic)
	if w := e.waits("Disegno"); w != "documents" {
		t.Fatalf("il cancello aspetta il documento della fase prima: %q", w)
	}
	e.approve("analysis")
	if reason, n := e.opened("Disegno"); reason != "documents" || n != 1 || e.phase("Disegno")["gate_status"] != "approved" {
		t.Fatalf("approvato il documento della fase prima il cancello si apre da solo: %q, %d", reason, n)
	}
	// Quel documento è già stato controllato: il cancello dopo non lo conta.
	if w := e.waits("Sviluppo"); w != "check" {
		t.Fatalf("il cancello dopo guarda solo ciò che viene dopo il precedente: %q", w)
	}
}
