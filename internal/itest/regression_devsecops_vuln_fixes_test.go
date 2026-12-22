//go:build devtools

package itest

import (
	"net/http"
)

func dsoVulnRegressionFixPush(e *dsoVulnRegressionEnv) map[string]any {
	orders, _ := dsoVulnRegressionServices()
	return map[string]any{"format": "regia.devsecops/v1", "service": orders, "ref": "fix/debug", "base_version": "1.0.0", "version": "1.0.3", "status": "ready",
		"engine":  "correttore",
		"changes": []any{map[string]any{"package": "debug", "from": "1.0.0", "to": "1.0.1", "strategy": "direct"}},
		"checks":  []any{map[string]any{"name": "test", "before": "passed", "after": "passed"}}, "tests": map[string]any{"before": 10, "after": 10}}
}

// dsoVulnRegressionFixField legge un campo del dettaglio di una correzione.
func dsoVulnRegressionFixField(e *dsoVulnRegressionEnv, ref, field string) any {
	e.t.Helper()
	return e.u("sec").do("GET", dsoVulnRegressionV+"/fixes/"+ref, nil, http.StatusOK)[field]
}

// dsoVulnRegressionFixCases: tentativi di correzione dei CI, firma, ritiro e regole di blocco.
func dsoVulnRegressionFixCases() []dsoVulnRegressionCase {
	const V = dsoVulnRegressionV
	const O = "/api/v1/devsecops"
	return []dsoVulnRegressionCase{
		{
			route: "POST /api/v1/devsecops/fix-attempts",
			allowed: func(e *dsoVulnRegressionEnv) {
				before := e.count(e.a, "fix_attempts", "")
				bearerDo(e.t, e.base, e.a.pipeTok, "POST", O+"/fix-attempts", dsoVulnRegressionFixPush(e), http.StatusAccepted)
				if n := e.count(e.a, "fix_attempts", ""); n != before+1 {
					e.t.Fatalf("tentativi registrati: %d, attesi %d", n, before+1)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				e.unchanged(e.a, func() {
					e.need(e.anon(), "POST", O+"/fix-attempts", dsoVulnRegressionFixPush(e), http.StatusUnauthorized)
					e.need(e.bearer(e.a.gateTok), "POST", O+"/fix-attempts", dsoVulnRegressionFixPush(e), http.StatusForbidden)
					e.need(e.bearer("rg_token_inesistente"), "POST", O+"/fix-attempts", dsoVulnRegressionFixPush(e), http.StatusUnauthorized)
				})
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", O+"/fix-attempts", dsoVulnRegressionFixPush(e), "dm", "sec", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				// Il servizio dello stesso nome si crea in B: in A non arriva niente.
				before := e.count(e.a, "fix_attempts", "")
				e.unchanged(e.a, func() {
					e.need(e.bearer(e.b.pipeTok), "POST", O+"/fix-attempts", dsoVulnRegressionFixPush(e), http.StatusAccepted)
				})
				if a, b := e.count(e.a, "fix_attempts", ""), e.count(e.b, "fix_attempts", ""); a != before || b != 1 {
					e.t.Fatalf("tentativi: A %d (attesi %d), B %d (atteso 1)", a, before, b)
				}
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/fixes/{id}/decision",
			allowed: func(e *dsoVulnRegressionEnv) {
				// FX-1 è rossa (override che rompe le prove): la respinge chi fa sicurezza, con la nota.
				r := e.u("sec").do("POST", V+"/fixes/FX-1/decision", map[string]any{"decision": "rejected", "note": "Override su una transitiva"}, http.StatusOK)
				if r["approval"] != "rejected" || dsoVulnRegressionFixField(e, "FX-1", "approval") != "rejected" {
					e.t.Fatalf("correzione non respinta: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				body := map[string]any{"decision": "approved"}
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/fixes/FX-1/decision", body, "lettore")
				// Il referente del team lavora le vulnerabilità ma il rosso lo firma solo la sicurezza.
				dsoVulnRegressionDeniedBy(e, http.StatusUnprocessableEntity, "POST", V+"/fixes/FX-1/decision", body, "lead", "dm")
				if got := dsoVulnRegressionFixField(e, "FX-1", "approval"); got != "pending" {
					e.t.Fatalf("stato della firma cambiato: %v", got)
				}
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				id := e.rowID("fix_attempts", "number = 1")
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "POST", V+"/fixes/"+id+"/decision", map[string]any{"decision": "approved"})
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "cfg", "POST", V+"/fixes/"+id+"/decision", map[string]any{"decision": "rejected", "note": "x"})
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/fixes/{id}/withdraw",
			allowed: func(e *dsoVulnRegressionEnv) {
				r := e.u("lead").do("POST", V+"/fixes/FX-2/withdraw", map[string]any{"note": "Ha rotto il checkout"}, http.StatusOK)
				if r["status"] != "withdrawn" || dsoVulnRegressionFixField(e, "FX-2", "status") != "withdrawn" {
					e.t.Fatalf("correzione non ritirata: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/fixes/FX-2/withdraw", map[string]any{"note": "x"}, "lettore")
				if got := dsoVulnRegressionFixField(e, "FX-2", "status"); got == "withdrawn" {
					e.t.Fatalf("correzione ritirata da chi non può")
				}
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				id := e.rowID("fix_attempts", "number = 2")
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "dm", "POST", V+"/fixes/"+id+"/withdraw", map[string]any{"note": "x"})
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "POST", V+"/fixes/"+id+"/withdraw", map[string]any{"note": "x"})
			},
		},
		{
			route: "PUT /api/v1/devsecops/vuln/config/fix-policy",
			allowed: func(e *dsoVulnRegressionEnv) {
				cur := dsoVulnRegressionPolicy(e, e.u, "/config/fix-policy")
				e.u("cfg").do("PUT", V+"/config/fix-policy", dsoVulnRegressionFixPolicyEdit(cur, 7), http.StatusOK)
				if got := dsoVulnRegressionPolicy(e, e.u, "/config/fix-policy")["max_coverage_drop"]; got != 7.0 {
					e.t.Fatalf("calo di copertura dopo il salvataggio: %v", got)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				cand := dsoVulnRegressionFixPolicyEdit(dsoVulnRegressionPolicy(e, e.u, "/config/fix-policy"), 7)
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "PUT", V+"/config/fix-policy", cand, "sec", "dm", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				cand := dsoVulnRegressionFixPolicyEdit(dsoVulnRegressionPolicy(e, e.u, "/config/fix-policy"), 7)
				e.unchanged(e.a, func() { e.ub("cfg").do("PUT", V+"/config/fix-policy", cand, http.StatusOK) })
				if got := dsoVulnRegressionPolicy(e, e.u, "/config/fix-policy")["max_coverage_drop"]; got == 7.0 {
					e.t.Fatalf("la politica di A è cambiata")
				}
			},
		},
	}
}
