//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
)

// La regola di un cancello è una modifica soggetta a doppia firma: chi la propone non la approva, e nemmeno chi non
// configura il cancello o chi è di un'altra organizzazione. Finché la seconda firma non c'è, la regola non cambia.
func TestRegressionDevSecOpsReleaseGateRulesNeedSecondSignature(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	policy := dsoReleaseRegressionPolicy("block")
	before := e.tableDump(a, "gate_policies", "gate_policy_versions")
	prop := a.dso.doRaw("PUT", "/api/v1/devsecops/gate/policies/staging", policy)
	prop.expect(t, http.StatusAccepted)
	id := dsoReleaseRegressionJSON(t, prop.body, "proposal_id").(string)
	approve := "/api/v1/config-proposals/" + id + "/approve"

	// Chi ha proposto non approva la propria modifica.
	a.dso.doRaw("POST", approve, nil).expect(t, http.StatusForbidden)
	// Chi non configura il cancello non approva: il release manager, un editor, un lettore.
	for name, who := range map[string]*user{"release manager": a.rm, "editor": a.ed, "lettore": a.viewer} {
		if r := who.doRaw("POST", approve, nil); r.status != http.StatusForbidden && r.status != http.StatusNotFound {
			t.Fatalf("%s: la proposta non va approvata da chi non configura il cancello: %d %s", name, r.status, r.body)
		}
	}
	// Un responsabile DevSecOps di un'altra organizzazione non la vede nemmeno.
	e.b.dso.doRaw("POST", approve, nil).expect(t, http.StatusNotFound)
	if after := e.tableDump(a, "gate_policies", "gate_policy_versions"); after != before {
		t.Fatalf("le firme respinte hanno cambiato la regola:\n%s\n%s", before, after)
	}
	if st := a.dso2.do("GET", "/api/v1/config-proposals/"+id, nil, http.StatusOK)["status"]; st != "pending" {
		t.Fatalf("la proposta non è più in attesa: %v", st)
	}

	// La seconda firma di un altro responsabile DevSecOps la rende effettiva.
	a.dso2.do("POST", approve, nil, http.StatusOK)
	if cfg := dsoReleaseRegressionGateConfig(a); !strings.Contains(cfg, `"environment":"staging"`) {
		t.Fatalf("la regola non è in vigore dopo la seconda firma: %s", cfg)
	}
	// E non è in vigore nell'altra organizzazione.
	if cfg := dsoReleaseRegressionGateConfig(e.b); strings.Contains(cfg, `"environment":"staging"`) {
		t.Fatalf("la regola è comparsa anche nell'altra organizzazione: %s", cfg)
	}
}

// L'override di un cancello lo decidono solo gli approvatori configurati: chi ha devsecops.admin senza essere
// approvatore, chi l'ha chiesto e chi è di un'altra organizzazione non lo decidono, e il cancello resta chiuso.
func TestRegressionDevSecOpsReleaseGateOverrideDecidedByApprovers(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	e.gateReady(a)
	version := a.version()
	ask := map[string]any{"format": "regia.devsecops/v1", "application": a.appCode, "environment": "prod", "version": version}
	decision := a.gateCli.do("POST", "/api/v1/devsecops/gate", ask, http.StatusConflict)["decision_id"].(string)

	// Senza motivazione l'override non nasce.
	a.ed.do("POST", "/api/v1/devsecops/gate/overrides", map[string]any{"decision": decision, "reason": " "}, http.StatusUnprocessableEntity)
	if n := e.count(a, "gate_overrides"); n != 0 {
		t.Fatalf("override senza motivazione scritti: %d", n)
	}
	a.ed.do("POST", "/api/v1/devsecops/gate/overrides", map[string]any{"decision": decision, "reason": "Hotfix urgente sul pagamento", "hours": 12}, http.StatusCreated)

	step := ""
	for _, ap := range a.admin.do("GET", "/api/v1/elements/"+a.appKey, nil, http.StatusOK)["approvals"].([]any) {
		for _, st := range ap.(map[string]any)["steps"].([]any) {
			if st.(map[string]any)["decision"] == "pending" {
				step = st.(map[string]any)["id"].(string)
			}
		}
	}
	if step == "" {
		t.Fatal("nessun passo di approvazione in attesa")
	}
	path := "/api/v1/approvals/steps/" + step + "/decision"
	status := func() string {
		var st string
		if err := e.d.Owner.QueryRow(t.Context(), `select status from gate_overrides where tenant_id = $1`, a.tenantID).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	gate := func(want int) { a.gateCli.do("POST", "/api/v1/devsecops/gate", ask, want) }

	denied := map[string]*user{"chi ha chiesto": a.ed, "responsabile DevSecOps non approvatore": a.dso2, "release manager": a.rm, "lettore": a.viewer}
	for name, who := range denied {
		if r := who.doRaw("POST", path, map[string]any{"decision": "approved"}); r.status != http.StatusForbidden {
			t.Fatalf("%s non deve decidere l'override: %d %s", name, r.status, r.body)
		}
	}
	if r := e.b.dso.doRaw("POST", path, map[string]any{"decision": "approved"}); r.status != http.StatusForbidden && r.status != http.StatusNotFound {
		t.Fatalf("l'altra organizzazione non deve decidere l'override: %d %s", r.status, r.body)
	}
	if st := status(); st != "pending" {
		t.Fatalf("l'override è cambiato dopo decisioni respinte: %s", st)
	}
	gate(http.StatusConflict)

	a.approver.do("POST", path, map[string]any{"decision": "approved", "comment": "Va bene per il pagamento"}, http.StatusNoContent)
	if st := status(); st != "approved" {
		t.Fatalf("stato dell'override dopo l'approvazione: %s", st)
	}
	gate(http.StatusOK)
}

// «Riscrivi per il business» legge soltanto: chi non legge gli elementi è respinto e chi è di un'altra organizzazione
// non trova il rilascio. Il testo lo scrive il fornitore AI, che nei test non c'è: la rotta è fuori dalla tabella.
func TestRegressionDevSecOpsReleaseAINotesReadsOnly(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	planID := a.plan(nil)
	tables := []string{"release_plans", "release_manual_items", "releases"}
	before := e.tableDump(a, tables...)
	body := map[string]any{"release": planID}
	a.outsider.doRaw("POST", "/api/v1/ai/release-notes", body).expect(t, http.StatusForbidden)
	r := e.b.viewer.doRaw("POST", "/api/v1/ai/release-notes", body)
	r.expect(t, http.StatusNotFound)
	if strings.Contains(r.body, planID) {
		t.Fatalf("la risposta all'altra organizzazione contiene il rilascio: %s", r.body)
	}
	if after := e.tableDump(a, tables...); after != before {
		t.Fatalf("le note hanno cambiato dei dati")
	}
}

// Un blocco del calendario dei change ferma davvero il gate di produzione: con il blocco sul giorno corrente la
// pipeline riceve 409, tolto il blocco passa. Il blocco lo crea chi configura il cancello, non il release manager.
func TestRegressionDevSecOpsReleaseBlackoutStopsGate(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	window := map[string]any{"kind": "window", "enabled": true, "level": "block",
		"params": map[string]any{"days": []int{}, "from": "00:00", "to": "00:00", "timezone": "Europe/Rome", "blackouts": []any{}}}
	a.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": false, "override_hours": 24, "rules": []any{window}}, http.StatusOK)
	ask := map[string]any{"format": "regia.devsecops/v1", "application": a.appCode, "environment": "prod", "version": "1.0.0"}
	a.gateCli.do("POST", "/api/v1/devsecops/gate", ask, http.StatusOK)

	// Il clock delle prove è il 1° dicembre 2026.
	body := map[string]any{"from": "2026-12-01", "to": "2026-12-01", "label": "Chiusura contabile"}
	a.rm.do("POST", "/api/v1/change-blackouts", body, http.StatusForbidden)
	a.gateCli.do("POST", "/api/v1/devsecops/gate", ask, http.StatusOK)
	id := a.dso.do("POST", "/api/v1/change-blackouts", body, http.StatusCreated)["id"].(string)
	r := a.gateCli.doRaw("POST", "/api/v1/devsecops/gate", ask)
	r.expect(t, http.StatusConflict)
	if !strings.Contains(r.body, "Chiusura contabile") {
		t.Fatalf("il motivo non cita il blocco: %s", r.body)
	}
	// Il blocco dell'altra organizzazione non tocca la prima.
	e.b.dso.do("POST", "/api/v1/change-blackouts", map[string]any{"from": "2026-12-02", "to": "2026-12-02", "label": "Altro"}, http.StatusCreated)
	a.rm.do("DELETE", "/api/v1/change-blackouts/"+id, nil, http.StatusForbidden)
	a.gateCli.do("POST", "/api/v1/devsecops/gate", ask, http.StatusConflict)
	a.dso.do("DELETE", "/api/v1/change-blackouts/"+id, nil, http.StatusNoContent)
	a.gateCli.do("POST", "/api/v1/devsecops/gate", ask, http.StatusOK)
}
