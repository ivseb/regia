//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
)

var dsoReleaseRegressionGateTables = []string{"gate_policies", "gate_policy_versions", "gate_evidence_map", "gate_decisions", "gate_overrides", "config_proposals", "approval_policies", "approval_requests"}

// dsoReleaseRegressionGateRule è la regola di prova: senza l'esito del controllo «test» il rilascio non passa.
func dsoReleaseRegressionGateRule() map[string]any {
	return map[string]any{"kind": "checks", "enabled": true, "level": "block", "params": map[string]any{"names": []string{"test"}}}
}

func dsoReleaseRegressionPolicy(mode string) map[string]any {
	return map[string]any{"mode": mode, "override_enabled": true, "override_hours": 24, "rules": []any{dsoReleaseRegressionGateRule()}}
}

// gateReady prepara una volta per organizzazione la politica di produzione (override consentiti) e chi li approva.
// A configurare è l'amministratore dell'organizzazione: serve solo a preparare il terreno, non è un «chi può» delle prove.
func (e *dsoReleaseRegressionEnv) gateReady(o *dsoReleaseRegressionOrg) {
	e.t.Helper()
	if o.gateConfigured {
		return
	}
	o.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", dsoReleaseRegressionPolicy("block"), http.StatusOK)
	o.admin.do("PUT", "/api/v1/devsecops/gate/approvers", map[string]any{"approvers": []any{map[string]any{"member": o.approver.member}}}, http.StatusOK)
	o.gateConfigured = true
}

// failedDecision chiede il gate alla pipeline per una versione nuova e restituisce la decisione fallita.
func (e *dsoReleaseRegressionEnv) failedDecision(o *dsoReleaseRegressionOrg) string {
	e.t.Helper()
	e.gateReady(o)
	r := o.gateCli.do("POST", "/api/v1/devsecops/gate", map[string]any{"format": "regia.devsecops/v1", "application": o.appCode, "environment": "prod", "version": o.version()}, http.StatusConflict)
	return r["decision_id"].(string)
}

// override chiede un override come editor e restituisce il suo identificativo.
func (e *dsoReleaseRegressionEnv) override(o *dsoReleaseRegressionOrg) string {
	e.t.Helper()
	d := e.failedDecision(o)
	return o.ed.do("POST", "/api/v1/devsecops/gate/overrides", map[string]any{"decision": d, "reason": "Hotfix urgente sul pagamento", "hours": 12}, http.StatusCreated)["id"].(string)
}

// approveProposal è la seconda firma: un secondo responsabile DevSecOps approva la proposta e la modifica entra in vigore.
func dsoReleaseRegressionApprove(t *testing.T, who *user, resp rawResp) {
	t.Helper()
	resp.expect(t, http.StatusAccepted)
	id, _ := dsoReleaseRegressionJSON(t, resp.body, "proposal_id").(string)
	if id == "" || dsoReleaseRegressionJSON(t, resp.body, "proposed") != true {
		t.Fatalf("attesa una proposta: %s", resp.body)
	}
	who.do("POST", "/api/v1/config-proposals/"+id+"/approve", nil, http.StatusOK)
}

func dsoReleaseRegressionGateConfig(o *dsoReleaseRegressionOrg) string {
	cfg := o.dso.do("GET", "/api/v1/devsecops/gate/config", nil, http.StatusOK)
	return jsonString(map[string]any{"policies": cfg["policies"], "approvers": cfg["approvers"], "evidence": cfg["evidence"]})
}

func dsoReleaseRegressionGateCases() []dsoReleaseRegressionCase {
	// rules: le quattro modifiche alla configurazione del cancello passano dalla doppia firma. Chi le propone è un
	// responsabile DevSecOps, chi non può è il release manager, e dopo la proposta non è cambiato niente.
	rules := func(route string, setup func(e *dsoReleaseRegressionEnv), call func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall,
		foreign int, applied func(t *testing.T, cfg string)) dsoReleaseRegressionCase {
		return dsoReleaseRegressionCase{route: route, prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			if setup != nil {
				setup(e)
			}
			c := call(e)
			before := dsoReleaseRegressionGateConfig(o)
			c.allowed, c.denied, c.foreign = o.dso, o.rm, e.b.dso
			c.wantOK, c.wantDenied, c.wantForeign = http.StatusAccepted, http.StatusForbidden, foreign
			c.tables = dsoReleaseRegressionGateTables
			c.observe = func() string { return dsoReleaseRegressionGateConfig(o) }
			c.effect = func(t *testing.T, r rawResp) {
				if cfg := dsoReleaseRegressionGateConfig(o); cfg != before {
					t.Fatalf("la proposta è già in vigore senza seconda firma")
				}
				dsoReleaseRegressionApprove(t, o.dso2, r)
				applied(t, dsoReleaseRegressionGateConfig(o))
			}
			return c
		}}
	}
	return []dsoReleaseRegressionCase{
		{route: "POST /api/v1/devsecops/gate", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			body := map[string]any{"format": "regia.devsecops/v1", "application": o.appCode, "environment": "prod", "version": o.version()}
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/gate", body: body,
				allowed: o.gateCli, denied: o.writeCli, foreign: e.b.gateCli, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusUnprocessableEntity,
				tables: []string{"gate_decisions"}, noLeak: []string{o.appCode + `","title"`},
				effect: func(t *testing.T, r rawResp) {
					if n := e.count(o, "gate_decisions"); n < 1 {
						t.Fatalf("decisione non registrata")
					}
				}}
		}},
		{route: "POST /api/v1/devsecops/gate/preview", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			body := map[string]any{"application": o.appCode, "environment": "prod", "version": o.version()}
			decisions := e.count(o, "gate_decisions")
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/gate/preview", body: body,
				allowed: o.viewer, denied: o.outsider, foreign: e.b.viewer, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusUnprocessableEntity,
				tables: []string{"gate_decisions", "gate_overrides"}, noLeak: []string{o.appKey},
				effect: func(t *testing.T, r rawResp) {
					if dsoReleaseRegressionJSON(t, r.body, "result") == nil {
						t.Fatalf("anteprima senza esito: %s", r.body)
					}
					if n := e.count(o, "gate_decisions"); n != decisions {
						t.Fatalf("l'anteprima ha registrato decisioni: %d → %d", decisions, n)
					}
				}}
		}},
		{route: "POST /api/v1/devsecops/gate/release", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			e.gateReady(o)
			version := o.version()
			body := map[string]any{"items": []any{map[string]any{"application": o.appCode, "environment": "prod", "version": version}}}
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/gate/release", body: body,
				allowed: o.viewer, denied: o.outsider, foreign: e.b.viewer, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusOK,
				tables: []string{"gate_decisions", "gate_overrides"}, noLeak: []string{version},
				effect: func(t *testing.T, r rawResp) {
					items, _ := dsoReleaseRegressionJSON(t, r.body, "items").([]any)
					if len(items) != 1 || items[0].(map[string]any)["blocked"] != true {
						t.Fatalf("il gate del rilascio dovrebbe dire una voce bloccata: %s", r.body)
					}
				}}
		}},
		rules("PUT /api/v1/devsecops/gate/policies/{env}", nil, func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			return dsoReleaseRegressionCall{method: "PUT", path: "/api/v1/devsecops/gate/policies/staging", body: dsoReleaseRegressionPolicy("warn")}
		}, http.StatusAccepted, func(t *testing.T, cfg string) {
			if !strings.Contains(strings.ToLower(cfg), `"environment":"staging"`) {
				t.Fatalf("la politica non è in vigore dopo la seconda firma: %s", cfg)
			}
		}),
		rules("DELETE /api/v1/devsecops/gate/policies/{env}", func(e *dsoReleaseRegressionEnv) {
			e.a.admin.do("PUT", "/api/v1/devsecops/gate/policies/uat", dsoReleaseRegressionPolicy("warn"), http.StatusOK)
		}, func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			return dsoReleaseRegressionCall{method: "DELETE", path: "/api/v1/devsecops/gate/policies/uat"}
		}, http.StatusNotFound, func(t *testing.T, cfg string) {
			if strings.Contains(cfg, `"environment":"uat"`) {
				t.Fatalf("la politica c'è ancora dopo la seconda firma: %s", cfg)
			}
		}),
		rules("PUT /api/v1/devsecops/gate/approvers", nil, func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			return dsoReleaseRegressionCall{method: "PUT", path: "/api/v1/devsecops/gate/approvers", body: map[string]any{"approvers": []any{map[string]any{"member": e.a.viewer.member}}}}
		}, http.StatusUnprocessableEntity, func(t *testing.T, cfg string) {
			if !strings.Contains(cfg, "viewer") {
				t.Fatalf("gli approvatori non sono cambiati dopo la seconda firma: %s", cfg)
			}
		}),
		rules("PUT /api/v1/devsecops/gate/evidence-map", func(e *dsoReleaseRegressionEnv) { e.control(e.a) }, func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			return dsoReleaseRegressionCall{method: "PUT", path: "/api/v1/devsecops/gate/evidence-map", body: map[string]any{"items": []any{map[string]any{"source": "tests", "control": e.a.controlKey}}}}
		}, http.StatusUnprocessableEntity, func(t *testing.T, cfg string) {
			if !strings.Contains(cfg, "tests") {
				t.Fatalf("la mappa delle evidenze non è cambiata dopo la seconda firma: %s", cfg)
			}
		}),
		{route: "POST /api/v1/devsecops/gate/overrides", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			decision := e.failedDecision(o)
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/gate/overrides", body: map[string]any{"decision": decision, "reason": "Hotfix urgente sul pagamento", "hours": 12},
				allowed: o.ed, denied: o.viewer, foreign: e.b.ed, wantOK: http.StatusCreated, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: []string{"gate_overrides", "approval_requests", "approval_steps"}, noLeak: []string{decision},
				effect: func(t *testing.T, r rawResp) {
					if dsoReleaseRegressionJSON(t, r.body, "status") != "pending" || e.count(o, "gate_overrides") != 1 {
						t.Fatalf("override non registrato in attesa: %s", r.body)
					}
				}}
		}},
		{route: "POST /api/v1/devsecops/gate/overrides/{id}/revoke", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			id := e.override(o)
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/devsecops/gate/overrides/" + id + "/revoke", body: map[string]any{"reason": "Non serve più"},
				allowed: o.dso, denied: o.ed, foreign: e.b.dso, wantOK: http.StatusNoContent, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: []string{"gate_overrides", "approval_requests", "approval_steps"}, noLeak: []string{id},
				effect: func(t *testing.T, r rawResp) {
					var st string
					if err := e.d.Owner.QueryRow(t.Context(), `select status from gate_overrides where tenant_id = $1 and id = $2`, o.tenantID, id).Scan(&st); err != nil || st != "revoked" {
						t.Fatalf("stato dell'override: %q %v", st, err)
					}
				}}
		}},
	}
}

// control crea una volta per organizzazione un controllo di conformità, per mappare le evidenze del cancello.
func (e *dsoReleaseRegressionEnv) control(o *dsoReleaseRegressionOrg) {
	e.t.Helper()
	if o.controlKey != "" {
		return
	}
	o.admin.do("POST", "/api/v1/grc/starters/dora", map[string]any{"enable": true}, http.StatusCreated)
	ctl := o.admin.do("POST", "/api/v1/grc/controls", map[string]any{"title": "Test eseguiti prima del rilascio",
		"requirements": []any{map[string]any{"ref": "dora:Art. 8"}}}, http.StatusCreated)
	o.controlKey = ctl["key"].(string)
}
