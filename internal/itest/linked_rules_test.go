//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Regole tra richiesta e progetto, e confronto tra due dati (mossa 3): l'organizzazione scrive nel
// processo, senza codice, che l'approvazione fa nascere il progetto (create_project), che la richiesta
// segue il progetto quando va in esecuzione (linked:enter:significato:esecuzione), che il cancello
// confronta la stima con il budget approvato (estimate_max: <= {approved_budget}), che un progetto
// nato senza richiesta ne ottiene una a ritroso (register_in_portfolio) e che i documenti del piano
// citano la richiesta d'origine ({{richiesta.titolo}}).
func TestRegoleCollegati(t *testing.T) {
	e := newDafareEnv(t)
	d := needDB(t)
	ctx := context.Background()
	admin, spo := e.users["admin"], e.users["spo"]
	act := func(kind string, params map[string]any) map[string]any {
		a := map[string]any{"kind": kind}
		if params != nil {
			a["params"] = params
		}
		return a
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := d.Owner.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Il progetto nasce solo se lo dice il processo: la creazione automatica del codice è spenta.
	if _, err := d.Owner.Exec(ctx, `insert into project_settings (tenant_id, auto_from_request) values ($1, false)
		on conflict (tenant_id) do update set auto_from_request = false`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}

	// Documenti del piano: un modello che cita la richiesta d'origine.
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	admin.do("POST", "/api/v1/kb/spaces/DOC/templates", map[string]any{"key": "origine", "name": "Origine",
		"body": "Richiesta d'origine: {{richiesta.titolo}} ({{richiesta.chiave}}). Stima: {{richiesta.estimate_max}}. Descrizione: {{richiesta.descrizione}}. Progetto: {{progetto.titolo}}."}, http.StatusCreated)
	admin.do("PUT", "/api/v1/projects/document-plan", map[string]any{
		"settings": map[string]any{"space_key": "DOC", "gate_mode": "warn"},
		"rows":     []map[string]any{{"key": "scheda", "name": "Scheda di origine", "condition": "type: project", "template": "origine"}},
	}, http.StatusOK)

	publish := func(proc string, mut func(def map[string]any), want int) map[string]any {
		t.Helper()
		def := admin.do("GET", "/api/v1/processes/"+proc, nil, http.StatusOK)["current"].(map[string]any)
		mut(def)
		admin.do("PUT", "/api/v1/processes/"+proc+"/draft", map[string]any{"definition": def, "notes": "regole collegati"}, http.StatusOK)
		return admin.do("POST", "/api/v1/processes/"+proc+"/publish", map[string]any{"notes": "regole collegati"}, want)
	}
	addRules := func(def map[string]any, rules ...map[string]any) {
		cur, _ := def["rules"].([]any)
		for _, r := range rules {
			cur = append(cur, r)
		}
		def["rules"] = cur
	}

	// --- Il confronto tra due dati: un fatto che non esiste si rifiuta alla pubblicazione ---------
	publish("demand_standard", func(def map[string]any) {
		def["gates"] = append(def["gates"].([]any), map[string]any{"key": "x", "name": "X", "condition": "estimate_max: <= {dato_inventato}", "message": "x"})
	}, http.StatusUnprocessableEntity)
	publish("demand_standard", func(def map[string]any) {
		def["gates"] = append(def["gates"].([]any), map[string]any{"key": "x", "name": "X", "condition": "estimate_max: <= {budget_approvato", "message": "x"})
	}, http.StatusUnprocessableEntity)

	// --- Il processo della richiesta e quello del progetto con le regole nuove ---------------------
	publish("demand_standard", func(def map[string]any) {
		def["gates"] = append(def["gates"].([]any), map[string]any{"key": "entro_budget", "name": "La stima sta nel budget",
			"condition": "estimate_max: <= {approved_budget}", "message": "la stima massima supera il budget approvato"})
		for _, tr := range def["transitions"].([]any) {
			m := tr.(map[string]any)
			if from := m["from"].([]any); len(from) == 1 && from[0] == "Valutazione" && m["to"] == "Prioritizzazione" {
				m["gates"] = append(m["gates"].([]any), "entro_budget")
			}
		}
		addRules(def,
			map[string]any{"key": "crea_progetto", "name": "Dall'approvazione nasce il progetto", "on": "enter:Pianificazione",
				"actions": []any{act("create_project", nil)}},
			map[string]any{"key": "segue_progetto", "name": "La richiesta segue il progetto", "on": "linked:enter:significato:esecuzione",
				"actions": []any{act("set_phase", map[string]any{"phase": "In esecuzione"})}},
		)
	}, http.StatusOK)
	publish("project_standard", func(def map[string]any) {
		addRules(def,
			// La richiesta di un progetto appena partito non è in una fase da cui si arrivi a «Valutazione»: saltata.
			map[string]any{"key": "porta_indietro", "name": "Prova di salto", "on": "enter:In esecuzione",
				"actions": []any{act("set_linked_phase", map[string]any{"phase": "Valutazione"})}},
			map[string]any{"key": "registra", "name": "Il progetto entra nel portafoglio", "on": "enter:In esecuzione",
				"actions": []any{act("register_in_portfolio", nil)}},
			map[string]any{"key": "chiude_richiesta", "name": "Chiude la richiesta", "on": "enter:Chiuso",
				"actions": []any{act("set_linked_phase", map[string]any{"phase": "Chiusa"})}},
		)
	}, http.StatusOK)

	// --- (c) Il cancello confronta la stima con il budget approvato -------------------------------
	newRequest := func(title string, high int) (id, key string) {
		br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "description": "Descrizione di " + title,
			"sponsor_id": spo.member, "estimate_high_cents": high}, http.StatusCreated)
		return br["id"].(string), br["key"].(string)
	}
	go2 := func(id string, want int, to ...string) {
		t.Helper()
		for _, s := range to {
			admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": s}, want)
		}
	}
	// Budget approvato 10.000 euro (budgetApprovato); stima massima 20.000: il cancello blocca.
	id, key := newRequest("Cassaforte digitale", 2_000_000)
	budgetApprovato(t, id)
	go2(id, http.StatusOK, "Inviata", "Triage", "Valutazione")
	blocked := admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Prioritizzazione"}, http.StatusUnprocessableEntity)
	if !strings.Contains(blocked["detail"].(string), "supera il budget approvato") {
		t.Fatalf("il cancello deve dire che la stima supera il budget: %v", blocked)
	}
	// Con la stima dentro il budget (8.000 contro 10.000) passa.
	admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_high_cents": 800_000}, http.StatusNoContent)
	go2(id, http.StatusOK, "Prioritizzazione", "Approvazione")

	// --- (a) L'approvazione fa nascere il progetto, per regola ------------------------------------
	inbox := spo.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)
	if len(inbox) != 1 {
		t.Fatalf("inbox dello sponsor: %v", inbox)
	}
	spo.do("POST", "/api/v1/approvals/steps/"+inbox[0].(map[string]any)["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if s := state(t, admin, key); s != "Pianificazione" {
		t.Fatalf("stato della richiesta: %s", s)
	}
	got := admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK)
	pr, _ := got["project"].(map[string]any)
	if pr == nil {
		t.Fatalf("la regola create_project non ha fatto nascere il progetto: %v", got)
	}
	pk, pid := pr["key"].(string), pr["id"].(string)
	if n := count(`select count(*) from activities where element_id::text = $1 and kind = 'rule' and field_key = 'crea_progetto' and added->>'action' = 'create_project'`, id); n != 1 {
		t.Fatalf("la storia della richiesta dice che l'ha fatto la regola: %d", n)
	}
	// Una seconda volta non fa nulla: il progetto è uno solo.
	if n := count(`select count(*) from project_requests where request_id::text = $1`, id); n != 1 {
		t.Fatalf("progetti della richiesta: %d", n)
	}

	// --- (e) Il documento del piano cita la richiesta d'origine -----------------------------------
	var pageKey string
	for _, it := range admin.do("GET", "/api/v1/projects/"+pk+"/document-plan", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["row_key"] == "scheda" {
			pageKey, _ = m["page_key"].(string)
		}
	}
	if pageKey == "" {
		t.Fatal("il documento della scheda di origine non è nato")
	}
	body := admin.do("GET", "/api/v1/kb/pages/"+pageKey, nil, http.StatusOK)["page"].(map[string]any)["body"].(string)
	for _, want := range []string{"Richiesta d'origine: Cassaforte digitale (" + key + ")", "Stima: 8000.", "Descrizione: Descrizione di Cassaforte digitale.", "Progetto: Cassaforte digitale."} {
		if !strings.Contains(body, want) {
			t.Fatalf("il documento deve contenere %q, ha: %s", want, body)
		}
	}
	if strings.Contains(body, "{{") {
		t.Fatalf("segnaposto rimasti nel documento: %s", body)
	}

	// --- (b) La richiesta segue il progetto che parte; chi non può è saltato e la storia lo dice ---
	admin.do("POST", "/api/v1/elements/"+pid+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusOK)
	if s := state(t, admin, key); s != "In esecuzione" {
		t.Fatalf("la richiesta deve seguire il progetto: %s", s)
	}
	if n := count(`select count(*) from activities where element_id::text = $1 and kind = 'state' and added->>'rule' = 'La richiesta segue il progetto'`, id); n != 1 {
		t.Fatalf("il passaggio l'ha fatto la regola degli elementi collegati: %d", n)
	}
	// «Valutazione» non è raggiungibile da dove stava la richiesta: saltata, e annotata sulla richiesta.
	if n := count(`select count(*) from activities where element_id::text = $1 and kind = 'rule' and field_key = 'porta_indietro' and added->>'note' like 'non applicata%'`, id); n != 1 {
		t.Fatalf("il salto deve restare nella cronologia della richiesta: %d", n)
	}
	if n := count(`select count(*) from automation_log where tenant_id = $1 and rule_key = 'porta_indietro' and status = 'not_applied'`, e.ten.TenantID); n != 1 {
		t.Fatalf("il registro delle esecuzioni deve dire che non è stata applicata: %d", n)
	}
	// Chiuso il progetto, la regola del progetto chiude la richiesta.
	go2(pid, http.StatusOK, "In chiusura", "Chiuso")
	if s := state(t, admin, key); s != "Chiusa" {
		t.Fatalf("la richiesta deve chiudersi con il progetto: %s", s)
	}
	if n := count(`select count(*) from activities where element_id::text = $1 and kind = 'state' and added->>'rule' = 'Chiude la richiesta'`, id); n != 1 {
		t.Fatalf("la chiusura l'ha fatta la regola set_linked_phase: %d", n)
	}

	// --- (d) Un progetto nato senza richiesta ne ottiene una a ritroso -----------------------------
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Home lab", "template": "agile", "body_text": "Il laboratorio di casa"}, http.StatusCreated)
	hk, hid := pj["key"].(string), pj["id"].(string)
	admin.do("PUT", "/api/v1/elements/"+hk+"/stakeholders/sponsor", map[string]any{"reason": "prova", "member_id": spo.member}, http.StatusOK)
	if n := count(`select count(*) from project_requests where project_id::text = $1`, hid); n != 0 {
		t.Fatalf("il progetto da zero non ha richieste: %d", n)
	}
	admin.do("POST", "/api/v1/elements/"+hid+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusOK)
	var rid, rtitle, rbody, rstate string
	if err := d.Owner.QueryRow(ctx, `select r.id::text, r.title, r.body_text, coalesce(o.name, '') from project_requests pr
		join elements r on r.tenant_id = pr.tenant_id and r.id = pr.request_id
		left join options o on o.tenant_id = r.tenant_id and o.id = r.state_id
		where pr.project_id::text = $1`, hid).Scan(&rid, &rtitle, &rbody, &rstate); err != nil {
		t.Fatalf("register_in_portfolio non ha creato e collegato la richiesta: %v", err)
	}
	if rtitle != "Home lab" || rbody != "Il laboratorio di casa" || rstate != "Bozza" {
		t.Fatalf("richiesta d'origine: %q %q %q", rtitle, rbody, rstate)
	}
	if n := count(`select count(*) from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id::text = $1 and r.key = 'sponsor' and sh.member_id::text = $2`, rid, spo.member); n != 1 {
		t.Fatalf("la richiesta d'origine ha lo stesso sponsor del progetto: %d", n)
	}
	// Una seconda volta (il progetto ha già la richiesta) non ne crea un'altra.
	go2(hid, http.StatusOK, "In chiusura")
	go2(hid, http.StatusOK, "In esecuzione")
	if n := count(`select count(*) from project_requests where project_id::text = $1`, hid); n != 1 {
		t.Fatalf("richieste del progetto dopo la seconda esecuzione: %d", n)
	}
}
