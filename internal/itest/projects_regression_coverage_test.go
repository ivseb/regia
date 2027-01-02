//go:build devtools

package itest

import "testing"

// projectsRegressionExceptions elenca le rotte che scrivono e non hanno le tre prove, con il motivo.
var projectsRegressionExceptions = map[string]string{}

// TestRegressionProjectsCoversWritingRoutes fa fallire la prova quando una rotta che scrive di
// internal/api/projects non compare in nessuna tabella di casi né tra le eccezioni motivate.
func TestRegressionProjectsCoversWritingRoutes(t *testing.T) {
	routes := demandRegressionRoutes(t, "../api/projects")
	covered := demandRegressionRoutesOf(projectsRegressionPlanCases(), projectsRegressionSupplierCases(),
		projectsRegressionGovernanceCases(), projectsRegressionLinkCases(), projectsRegressionOversightCases())
	demandRegressionCheckCoverage(t, routes, covered, projectsRegressionExceptions)
	if len(routes) < 40 {
		t.Fatalf("estratte solo %d rotte che scrivono: l'estrazione dal sorgente non funziona più", len(routes))
	}
}
