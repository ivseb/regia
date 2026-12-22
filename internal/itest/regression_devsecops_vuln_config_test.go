//go:build devtools

package itest

import (
	"net/http"
)

// dsoVulnRegressionPolicy legge la politica corrente (SLA, correzioni o Renovate) di chi la può leggere.
func dsoVulnRegressionPolicy(e *dsoVulnRegressionEnv, side func(string) *user, path string) map[string]any {
	e.t.Helper()
	return dsoVulnRegressionObj(side("cfg").do("GET", dsoVulnRegressionV+path, nil, http.StatusOK)["policy"])
}

// dsoVulnRegressionSlaPolicy restituisce una copia della politica con la matrice delle scadenze ritoccata.
func dsoVulnRegressionSlaPolicy(pol map[string]any, days float64) map[string]any {
	cand := map[string]any{}
	for k, v := range pol {
		cand[k] = v
	}
	m := map[string]any{}
	for sev, row := range dsoVulnRegressionObj(pol["matrix"]) {
		r := map[string]any{}
		for cr, v := range dsoVulnRegressionObj(row) {
			r[cr] = v
		}
		m[sev] = r
	}
	dsoVulnRegressionObj(m["low"])["low"] = days
	cand["matrix"] = m
	return cand
}

func dsoVulnRegressionFixPolicyEdit(pol map[string]any, drop float64) map[string]any {
	cand := map[string]any{}
	for k, v := range pol {
		cand[k] = v
	}
	cand["max_coverage_drop"] = drop
	return cand
}

func dsoVulnRegressionRenovateEdit(pol map[string]any, days float64) map[string]any {
	cand := map[string]any{}
	for k, v := range pol {
		cand[k] = v
	}
	classes := map[string]any{}
	for k, v := range dsoVulnRegressionObj(pol["classes"]) {
		c := map[string]any{}
		for ck, cv := range dsoVulnRegressionObj(v) {
			c[ck] = cv
		}
		classes[k] = c
	}
	dsoVulnRegressionObj(classes["high"])["min_release_age_days"] = days
	cand["classes"] = classes
	return cand
}

// dsoVulnRegressionConfigCases: le regole che stabiliscono scadenze, correzioni e Renovate.
func dsoVulnRegressionConfigCases() []dsoVulnRegressionCase {
	const V = dsoVulnRegressionV
	slaDays := func(e *dsoVulnRegressionEnv, side func(string) *user) float64 {
		row := dsoVulnRegressionObj(dsoVulnRegressionObj(dsoVulnRegressionPolicy(e, side, "/config")["matrix"])["low"])
		d, _ := row["low"].(float64)
		return d
	}
	return []dsoVulnRegressionCase{
		{
			route: "PUT /api/v1/devsecops/vuln/config/policy",
			allowed: func(e *dsoVulnRegressionEnv) {
				cur := dsoVulnRegressionPolicy(e, e.u, "/config")
				e.u("cfg").do("PUT", V+"/config/policy", dsoVulnRegressionSlaPolicy(cur, 77), http.StatusOK)
				if got := slaDays(e, e.u); got != 77 {
					e.t.Fatalf("scadenza dopo il salvataggio: %v", got)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				cand := dsoVulnRegressionSlaPolicy(dsoVulnRegressionPolicy(e, e.u, "/config"), 77)
				// Chi lavora le vulnerabilità da sicurezza non cambia le scadenze: lo fa chi configura DevSecOps.
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "PUT", V+"/config/policy", cand, "sec", "dm", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				// Non ci sono identificativi da usare: chi configura B salva la politica di B e quella di A resta com'è.
				cand := dsoVulnRegressionSlaPolicy(dsoVulnRegressionPolicy(e, e.u, "/config"), 77)
				before := slaDays(e, e.u)
				e.unchanged(e.a, func() { e.ub("cfg").do("PUT", V+"/config/policy", cand, http.StatusOK) })
				if got := slaDays(e, e.u); got != before || slaDays(e, e.ub) != 77 {
					e.t.Fatalf("la politica di A è cambiata: %v, quella di B %v", got, slaDays(e, e.ub))
				}
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/config/policy/preview",
			allowed: func(e *dsoVulnRegressionEnv) {
				cand := dsoVulnRegressionSlaPolicy(dsoVulnRegressionPolicy(e, e.u, "/config"), 77)
				e.unchanged(e.a, func() { e.u("cfg").do("POST", V+"/config/policy/preview", cand, http.StatusOK) })
				if got := slaDays(e, e.u); got == 77 {
					e.t.Fatalf("l'anteprima ha salvato la politica")
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				cand := dsoVulnRegressionSlaPolicy(dsoVulnRegressionPolicy(e, e.u, "/config"), 77)
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/config/policy/preview", cand, "sec", "dm", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				cand := dsoVulnRegressionSlaPolicy(dsoVulnRegressionPolicy(e, e.u, "/config"), 77)
				dsoVulnRegressionIsolatedBy(e, http.StatusOK, "cfg", "POST", V+"/config/policy/preview", cand)
			},
		},
		{
			route: "PUT /api/v1/devsecops/vuln/config/renovate-policy",
			allowed: func(e *dsoVulnRegressionEnv) {
				cur := dsoVulnRegressionPolicy(e, e.u, "/config/renovate-policy")
				e.u("sec").do("PUT", V+"/config/renovate-policy", dsoVulnRegressionRenovateEdit(cur, 21), http.StatusOK)
				got := dsoVulnRegressionObj(dsoVulnRegressionObj(dsoVulnRegressionPolicy(e, e.u, "/config/renovate-policy")["classes"])["high"])["min_release_age_days"]
				if got != 21.0 {
					e.t.Fatalf("giorni di stabilità dopo il salvataggio: %v", got)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				cand := dsoVulnRegressionRenovateEdit(dsoVulnRegressionPolicy(e, e.u, "/config/renovate-policy"), 21)
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "PUT", V+"/config/renovate-policy", cand, "dm", "lead", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				// Nessun identificativo: chi fa sicurezza in B salva la politica di B e quella di A resta com'è.
				cand := dsoVulnRegressionRenovateEdit(dsoVulnRegressionPolicy(e, e.u, "/config/renovate-policy"), 21)
				e.unchanged(e.a, func() { e.ub("sec").do("PUT", V+"/config/renovate-policy", cand, http.StatusOK) })
				got := dsoVulnRegressionObj(dsoVulnRegressionObj(dsoVulnRegressionPolicy(e, e.u, "/config/renovate-policy")["classes"])["high"])["min_release_age_days"]
				if got == 21.0 {
					e.t.Fatalf("la politica di A è cambiata")
				}
			},
		},
	}
}
