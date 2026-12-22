//go:build devtools

package itest

import (
	"context"
	"net/http"
	"time"
)

func dsoVulnRegressionExceptionBody(e *dsoVulnRegressionEnv) map[string]any {
	return map[string]any{"ids": []string{e.ids["CVE-2026-90011"]}, "reason": "Componente non raggiungibile dall'esterno",
		"until": e.today.AddDate(0, 0, 20).Format(time.DateOnly)}
}

func dsoVulnRegressionExceptionRules(member string) []any {
	return []any{map[string]any{"when": map[string]any{}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"member": member}}}}}}
}

// dsoVulnRegressionExceptionRow legge stato e rischio di un'eccezione dal database.
func dsoVulnRegressionExceptionRow(e *dsoVulnRegressionEnv, id string) (status string, hasRisk bool) {
	e.t.Helper()
	if err := e.d.Owner.QueryRow(context.Background(), `select status, risk_element_id is not null from vuln_exceptions where id = $1::uuid`, id).Scan(&status, &hasRisk); err != nil {
		e.t.Fatalf("eccezione: %v", err)
	}
	return status, hasRisk
}

// dsoVulnRegressionExceptionCases: eccezioni alle vulnerabilità, il loro rischio, la revoca e la politica di approvazione.
func dsoVulnRegressionExceptionCases() []dsoVulnRegressionCase {
	const V = dsoVulnRegressionV
	return []dsoVulnRegressionCase{
		{
			route: "POST /api/v1/devsecops/vuln/exceptions",
			allowed: func(e *dsoVulnRegressionEnv) {
				before := e.count(e.a, "vuln_exceptions", "")
				r := e.u("dm").do("POST", V+"/exceptions", dsoVulnRegressionExceptionBody(e), http.StatusCreated)
				items := dsoVulnRegressionList(r["items"])
				if len(items) != 1 || e.count(e.a, "vuln_exceptions", "") != before+1 || dsoVulnRegressionObj(items[0])["status"] != "pending" || e.stage("CVE-2026-90011") != "open" {
					e.t.Fatalf("eccezione non richiesta: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/exceptions", dsoVulnRegressionExceptionBody(e), "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "dm", "POST", V+"/exceptions", dsoVulnRegressionExceptionBody(e))
			},
		},
		{
			route: "PATCH /api/v1/devsecops/vuln/exceptions/{id}",
			allowed: func(e *dsoVulnRegressionEnv) {
				r := e.u("dm").do("PATCH", V+"/exceptions/"+e.excID["web"], map[string]any{"risk": e.riskKey}, http.StatusOK)
				if _, linked := dsoVulnRegressionExceptionRow(e, e.excID["web"]); !linked || r["risk_key"] != e.riskKey {
					e.t.Fatalf("rischio non collegato: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "PATCH", V+"/exceptions/"+e.excID["web"], map[string]any{"risk": e.riskKey}, "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "dm", "PATCH", V+"/exceptions/"+e.excID["web"], map[string]any{"risk": ""})
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "cfg", "PATCH", V+"/exceptions/"+e.excID["web"], map[string]any{"risk": ""})
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/exceptions/{id}/revoke",
			allowed: func(e *dsoVulnRegressionEnv) {
				// Chi l'ha chiesta la ritira.
				e.u("dm").do("POST", V+"/exceptions/"+e.excID["ord"]+"/revoke", map[string]any{"comment": "Non serve più"}, http.StatusOK)
				if st, _ := dsoVulnRegressionExceptionRow(e, e.excID["ord"]); st != "revoked" || e.stage("CVE-2026-90003") != "open" {
					e.t.Fatalf("eccezione non revocata: %s, vulnerabilità %s", st, e.stage("CVE-2026-90003"))
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				// Né un'altra persona che lavora le vulnerabilità né chi legge soltanto: la ritira chi l'ha chiesta o chi configura.
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/exceptions/"+e.excID["ord"]+"/revoke", map[string]any{"comment": "x"}, "lead", "sec", "lettore")
				if st, _ := dsoVulnRegressionExceptionRow(e, e.excID["ord"]); st != "pending" {
					e.t.Fatalf("stato cambiato: %s", st)
				}
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "dm", "POST", V+"/exceptions/"+e.excID["ord"]+"/revoke", map[string]any{"comment": "x"})
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "cfg", "POST", V+"/exceptions/"+e.excID["ord"]+"/revoke", map[string]any{"comment": "x"})
			},
		},
		{
			route: "PUT /api/v1/devsecops/vuln/config/exception-policy",
			allowed: func(e *dsoVulnRegressionEnv) {
				// La politica è una voce sensibile: chi configura DevSecOps la propone e un'altra persona la approva.
				before := e.count(e.a, "config_proposals", "")
				r := e.u("cfg").do("PUT", V+"/config/exception-policy", map[string]any{"rules": dsoVulnRegressionExceptionRules(e.u("vlead").member)}, http.StatusAccepted)
				if r["proposed"] != true || e.count(e.a, "config_proposals", "") != before+1 {
					e.t.Fatalf("proposta non registrata: %v", r)
				}
				if rules := dsoVulnRegressionList(dsoVulnRegressionObj(e.u("cfg").do("GET", V+"/config", nil, http.StatusOK)["exception_policy"])["rules"]); len(rules) != 1 ||
					jsonString(rules) == jsonString(dsoVulnRegressionExceptionRules(e.u("vlead").member)) {
					e.t.Fatalf("la politica è cambiata prima dell'approvazione: %s", jsonString(rules))
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "PUT", V+"/config/exception-policy", map[string]any{"rules": dsoVulnRegressionExceptionRules(e.u("vlead").member)}, "sec", "dm", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				// Gli approvatori di A non esistono in B.
				dsoVulnRegressionIsolatedBy(e, http.StatusUnprocessableEntity, "cfg", "PUT", V+"/config/exception-policy", map[string]any{"rules": dsoVulnRegressionExceptionRules(e.u("lead").member)})
			},
		},
	}
}
