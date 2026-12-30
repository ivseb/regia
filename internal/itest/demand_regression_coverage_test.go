//go:build devtools

package itest

import "testing"

// demandRegressionExceptions: rotte che scrivono senza le tre prove, con il motivo.
var demandRegressionExceptions = map[string]string{}

// TestRegressionDemandCoversWritingRoutes fallisce se una rotta che scrive dei gestori di
// internal/api/demand non ha il suo caso nelle tabelle (positiva, diniego, isolamento) né
// un'eccezione motivata.
func TestRegressionDemandCoversWritingRoutes(t *testing.T) {
	routes := demandRegressionRoutes(t, "../api/demand")
	covered := demandRegressionRoutesOf(demandRegressionRequestCases(), demandRegressionQuestionCases(), demandRegressionCampaignCases(), demandRegressionAICases(), demandRegressionCitedCases())
	demandRegressionCheckCoverage(t, routes, covered, demandRegressionExceptions)
	if len(routes) < 20 {
		t.Errorf("l'estrazione delle rotte ha trovato solo %d rotte: l'espressione regolare non legge più i gestori", len(routes))
	}
}
