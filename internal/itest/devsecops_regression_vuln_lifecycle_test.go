//go:build devtools

package itest

import (
	"context"
	"net/http"
	"time"
)

func dsoVulnRegressionManualBody(e *dsoVulnRegressionEnv, ref string) map[string]any {
	return map[string]any{"application": e.apps["ORD"], "kind": "audit", "title": "Log con dati personali", "severity": "medium", "reference": ref}
}

func dsoVulnRegressionTitle(e *dsoVulnRegressionEnv, id string) string {
	e.t.Helper()
	var s string
	if err := e.d.Owner.QueryRow(context.Background(), `select package from findings where id = $1::uuid`, id).Scan(&s); err != nil {
		e.t.Fatalf("titolo del rilievo: %v", err)
	}
	return s
}

func dsoVulnRegressionStatementBody(e *dsoVulnRegressionEnv) map[string]any {
	return map[string]any{"cve": "CVE-2026-90013", "application": e.apps["WEB"], "status": "not_affected",
		"justification": "vulnerable_code_not_in_execute_path", "note": "Il percorso non viene eseguito", "until": e.today.AddDate(0, 0, 60).Format(time.DateOnly)}
}

// dsoVulnRegressionLifecycleCases: presa in carico, chiusura e riapertura (azioni in blocco), rilievi a mano e dichiarazioni.
func dsoVulnRegressionLifecycleCases() []dsoVulnRegressionCase {
	const V = dsoVulnRegressionV
	return []dsoVulnRegressionCase{
		{
			route: "POST /api/v1/devsecops/vuln/bulk",
			allowed: func(e *dsoVulnRegressionEnv) {
				r := e.u("dm").do("POST", V+"/bulk", map[string]any{"ids": []string{e.ids["CVE-2026-90005"]}, "action": "take"}, http.StatusOK)
				if r["changed"] != 1.0 || r["skipped"] != 0.0 || e.stage("CVE-2026-90005") != "taken" {
					e.t.Fatalf("presa in carico: %v, stadio %s", r, e.stage("CVE-2026-90005"))
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/bulk", map[string]any{"ids": []string{e.ids["CVE-2026-90005"]}, "action": "take"}, "lettore")
				if e.stage("CVE-2026-90005") != "open" {
					e.t.Fatalf("stadio cambiato: %s", e.stage("CVE-2026-90005"))
				}
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "dm", "POST", V+"/bulk", map[string]any{"ids": []string{e.ids["CVE-2026-90005"]}, "action": "take"})
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "POST", V+"/bulk", map[string]any{"ids": []string{e.ids["CVE-2026-90001"]}, "action": "resolve"})
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/manual",
			allowed: func(e *dsoVulnRegressionEnv) {
				before := e.count(e.a, "findings", "")
				r := e.u("sec").do("POST", V+"/manual", dsoVulnRegressionManualBody(e, "AUD-2026-07"), http.StatusCreated)
				id, _ := r["id"].(string)
				if id == "" || e.count(e.a, "findings", "") != before+1 || dsoVulnRegressionTitle(e, id) != "Log con dati personali" {
					e.t.Fatalf("rilievo a mano non registrato: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/manual", dsoVulnRegressionManualBody(e, "AUD-2026-07"), "dm", "lead", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				// L'applicazione di A non è nel catalogo di B: la richiesta è respinta come valore non valido.
				dsoVulnRegressionIsolatedBy(e, http.StatusUnprocessableEntity, "sec", "POST", V+"/manual", dsoVulnRegressionManualBody(e, "AUD-2026-07"))
				if n := e.count(e.b, "findings", ""); n != 0 {
					e.t.Fatalf("rilievi creati in B: %d", n)
				}
			},
		},
		{
			route: "PATCH /api/v1/devsecops/vuln/manual/{id}",
			allowed: func(e *dsoVulnRegressionEnv) {
				e.u("sec").do("PATCH", V+"/manual/"+e.manualID, map[string]any{"title": "Sessione senza scadenza né rinnovo", "severity": "critical"}, http.StatusOK)
				if got := dsoVulnRegressionTitle(e, e.manualID); got != "Sessione senza scadenza né rinnovo" {
					e.t.Fatalf("titolo dopo la correzione: %q", got)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "PATCH", V+"/manual/"+e.manualID, map[string]any{"title": "Altro titolo"}, "dm", "lead", "lettore")
				if got := dsoVulnRegressionTitle(e, e.manualID); got != "Sessione senza scadenza" {
					e.t.Fatalf("titolo cambiato: %q", got)
				}
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "PATCH", V+"/manual/"+e.manualID, map[string]any{"title": "Altro titolo"})
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/statements",
			allowed: func(e *dsoVulnRegressionEnv) {
				before := e.count(e.a, "vuln_statements", "")
				r := e.u("vlead").do("POST", V+"/statements", dsoVulnRegressionStatementBody(e), http.StatusCreated)
				if e.count(e.a, "vuln_statements", "") != before+1 || dsoVulnRegressionObj(r["statement"])["id"] == nil {
					e.t.Fatalf("dichiarazione non registrata: %v", r)
				}
				if e.stage("CVE-2026-90013") != "not_affected" {
					e.t.Fatalf("la vulnerabilità non è passata a «non ci riguarda»: %s %v", e.stage("CVE-2026-90013"), r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/statements", dsoVulnRegressionStatementBody(e), "lettore")
				// Il referente di un altro team non dichiara sulle applicazioni che non guida.
				dsoVulnRegressionDeniedBy(e, http.StatusUnprocessableEntity, "POST", V+"/statements", dsoVulnRegressionStatementBody(e), "lead", "dm")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusUnprocessableEntity, "dm", "POST", V+"/statements", dsoVulnRegressionStatementBody(e))
				dsoVulnRegressionIsolatedBy(e, http.StatusUnprocessableEntity, "sec", "POST", V+"/statements", dsoVulnRegressionStatementBody(e))
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/statements/{id}/revoke",
			allowed: func(e *dsoVulnRegressionEnv) {
				r := e.u("vlead").do("POST", V+"/statements/"+e.stmtID+"/revoke", map[string]any{"note": "Il percorso ora è raggiungibile"}, http.StatusOK)
				if e.count(e.a, "vuln_statements", "and revoked_at is not null") != 1 || r["ended"] != 1.0 {
					e.t.Fatalf("dichiarazione non revocata: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/statements/"+e.stmtID+"/revoke", map[string]any{"note": "x"}, "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "dm", "POST", V+"/statements/"+e.stmtID+"/revoke", map[string]any{"note": "x"})
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "POST", V+"/statements/"+e.stmtID+"/revoke", map[string]any{"note": "x"})
			},
		},
	}
}
