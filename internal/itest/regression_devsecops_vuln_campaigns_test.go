//go:build devtools

package itest

import (
	"context"
	"net/http"
)

func dsoVulnRegressionCampaignBody() map[string]any {
	return map[string]any{"cve": "CVE-2026-90002", "title": "express ovunque",
		"recipe": map[string]any{"package": "express", "safe_version": "4.21.0", "strategy": "direct"}}
}

func dsoVulnRegressionRecipeBody() map[string]any {
	return map[string]any{"package": "qs", "safe_version": "6.11.2", "strategy": "direct", "notes": "Aggiornamento diretto"}
}

func dsoVulnRegressionCampaignStatus(e *dsoVulnRegressionEnv) string {
	e.t.Helper()
	var s string
	if err := e.d.Owner.QueryRow(context.Background(), `select status from vuln_campaigns where id = $1::uuid`, e.campID).Scan(&s); err != nil {
		e.t.Fatalf("stato della campagna: %v", err)
	}
	return s
}

func dsoVulnRegressionRecipeVersion(e *dsoVulnRegressionEnv) string {
	e.t.Helper()
	var s string
	if err := e.d.Owner.QueryRow(context.Background(), `select safe_version from vuln_recipes where id = $1::uuid`, e.recipeID).Scan(&s); err != nil {
		e.t.Fatalf("versione della ricetta: %v", err)
	}
	return s
}

// dsoVulnRegressionCampaignCases: campagne di bonifica e ricette (chi fa sicurezza), Renovate e invii dei CI.
func dsoVulnRegressionCampaignCases() []dsoVulnRegressionCase {
	const V = dsoVulnRegressionV
	const O = "/api/v1/devsecops"
	upd := func() map[string]any {
		orders, _ := dsoVulnRegressionServices()
		return map[string]any{"format": "regia.devsecops/v1", "service": orders, "engine": "renovate", "updates": []any{map[string]any{
			"ref": "renovate/minimatch-3.x", "title": "Update dependency minimatch", "update_type": "minor",
			"packages": []any{map[string]any{"name": "minimatch", "from": "3.0.4", "to": "3.1.2"}}}}}
	}
	return []dsoVulnRegressionCase{
		{
			route: "POST /api/v1/devsecops/vuln/campaigns",
			allowed: func(e *dsoVulnRegressionEnv) {
				before := e.count(e.a, "vuln_campaigns", "")
				r := e.u("sec").do("POST", V+"/campaigns", dsoVulnRegressionCampaignBody(), http.StatusCreated)
				if e.count(e.a, "vuln_campaigns", "") != before+1 || r["code"] != "CMP-2" {
					e.t.Fatalf("campagna non aperta: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/campaigns", dsoVulnRegressionCampaignBody(), "dm", "lead", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				// La CVE di A non esiste in B: nessun bersaglio, nessuna campagna.
				dsoVulnRegressionIsolatedBy(e, http.StatusUnprocessableEntity, "sec", "POST", V+"/campaigns", dsoVulnRegressionCampaignBody())
				if n := e.count(e.b, "vuln_campaigns", ""); n != 0 {
					e.t.Fatalf("campagne create in B: %d", n)
				}
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/campaigns/{id}/close",
			allowed: func(e *dsoVulnRegressionEnv) {
				r := e.u("sec").do("POST", V+"/campaigns/"+e.campID+"/close", map[string]any{"note": "Passa alla campagna di gennaio"}, http.StatusOK)
				if r["status"] != "closed" || dsoVulnRegressionCampaignStatus(e) != "closed" {
					e.t.Fatalf("campagna non chiusa: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/campaigns/"+e.campID+"/close", map[string]any{"note": "x"}, "dm", "lead", "lettore")
				if s := dsoVulnRegressionCampaignStatus(e); s == "closed" {
					e.t.Fatalf("campagna chiusa da chi non può")
				}
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "POST", V+"/campaigns/"+e.campID+"/close", map[string]any{"note": "x"})
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "cfg", "POST", V+"/campaigns/CMP-1/close", map[string]any{"note": "x"})
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "POST", V+"/campaigns/CMP-1/close", map[string]any{"note": "x"})
			},
		},
		{
			route: "POST /api/v1/devsecops/vuln/recipes",
			allowed: func(e *dsoVulnRegressionEnv) {
				before := e.count(e.a, "vuln_recipes", "")
				r := e.u("sec").do("POST", V+"/recipes", dsoVulnRegressionRecipeBody(), http.StatusCreated)
				if e.count(e.a, "vuln_recipes", "") != before+1 || r["package"] != "qs" {
					e.t.Fatalf("ricetta non salvata: %v", r)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", V+"/recipes", dsoVulnRegressionRecipeBody(), "dm", "lead", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				// Nessun identificativo: la ricetta di chi fa sicurezza in B resta in B.
				before := e.count(e.a, "vuln_recipes", "")
				e.unchanged(e.a, func() { e.ub("sec").do("POST", V+"/recipes", dsoVulnRegressionRecipeBody(), http.StatusCreated) })
				if e.count(e.a, "vuln_recipes", "") != before || e.count(e.b, "vuln_recipes", "") != 1 {
					e.t.Fatalf("ricette: A %d, B %d", e.count(e.a, "vuln_recipes", ""), e.count(e.b, "vuln_recipes", ""))
				}
			},
		},
		{
			route: "PUT /api/v1/devsecops/vuln/recipes/{id}",
			allowed: func(e *dsoVulnRegressionEnv) {
				body := map[string]any{"package": "minimatch", "safe_version": "3.1.9", "strategy": "direct"}
				e.u("sec").do("PUT", V+"/recipes/"+e.recipeID, body, http.StatusOK)
				if got := dsoVulnRegressionRecipeVersion(e); got != "3.1.9" {
					e.t.Fatalf("versione della ricetta: %s", got)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				body := map[string]any{"package": "minimatch", "safe_version": "3.1.9", "strategy": "direct"}
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "PUT", V+"/recipes/"+e.recipeID, body, "dm", "lead", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				body := map[string]any{"package": "minimatch", "safe_version": "3.1.9", "strategy": "direct"}
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "PUT", V+"/recipes/"+e.recipeID, body)
			},
		},
		{
			route: "POST /api/v1/devsecops/dependency-updates",
			allowed: func(e *dsoVulnRegressionEnv) {
				bearerDo(e.t, e.base, e.a.pipeTok, "POST", O+"/dependency-updates", upd(), http.StatusAccepted)
				if n := e.count(e.a, "dependency_updates", ""); n != 1 {
					e.t.Fatalf("aggiornamenti registrati: %d", n)
				}
			},
			denied: func(e *dsoVulnRegressionEnv) {
				e.unchanged(e.a, func() {
					e.need(e.anon(), "POST", O+"/dependency-updates", upd(), http.StatusUnauthorized)
					e.need(e.bearer(e.a.gateTok), "POST", O+"/dependency-updates", upd(), http.StatusForbidden)
					e.need(e.bearer("rg_token_inesistente"), "POST", O+"/dependency-updates", upd(), http.StatusUnauthorized)
				})
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", O+"/dependency-updates", upd(), "dm", "sec", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				// Il token di B manda un servizio con lo stesso nome di quello di A: i servizi si creano da soli, ma in B.
				// In A non arriva niente.
				e.unchanged(e.a, func() {
					e.need(e.bearer(e.b.pipeTok), "POST", O+"/dependency-updates", upd(), http.StatusAccepted)
				})
				if a, b := e.count(e.a, "dependency_updates", ""), e.count(e.b, "dependency_updates", ""); a != 0 || b != 1 {
					e.t.Fatalf("aggiornamenti: A %d (attesi 0), B %d (atteso 1)", a, b)
				}
			},
		},
		{
			route: "POST /api/v1/devsecops/renovate/services/{id}/read",
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", O+"/renovate/services/orders-api/read", nil, "dm", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "POST", O+"/renovate/services/"+e.rowID("services", "name = 'orders-api'")+"/read", nil)
			},
		},
		{
			route: "POST /api/v1/devsecops/renovate/services/{id}/propose",
			denied: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionDeniedBy(e, http.StatusForbidden, "POST", O+"/renovate/services/orders-api/propose", nil, "dm", "lettore")
			},
			isolated: func(e *dsoVulnRegressionEnv) {
				dsoVulnRegressionIsolatedBy(e, http.StatusNotFound, "sec", "POST", O+"/renovate/services/"+e.rowID("services", "name = 'orders-api'")+"/propose", nil)
			},
		},
	}
}
