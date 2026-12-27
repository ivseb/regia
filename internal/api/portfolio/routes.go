package portfolio

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/scorecards", shared.InTenant(s.listScorecards))
	mux.HandleFunc("GET /api/v1/scorecards/{key}", shared.InTenant(s.getScorecard))
	mux.HandleFunc("PUT /api/v1/scorecards/{key}/draft", shared.InTenant(s.saveScorecardDraft))
	mux.HandleFunc("DELETE /api/v1/scorecards/{key}/draft", shared.InTenant(s.discardScorecardDraft))
	mux.HandleFunc("POST /api/v1/scorecards/{key}/publish", shared.InTenant(s.publishScorecard))
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/evaluation", shared.InTenant(s.getEvaluation))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/evaluation", shared.InTenant(s.scoreRequest))
	mux.HandleFunc("GET /api/v1/portfolio/ranking", shared.InTenant(s.getRanking))
	mux.HandleFunc("GET /api/v1/portfolio/ranking.csv", shared.InTenant(s.rankingCSV))
	mux.HandleFunc("PUT /api/v1/portfolio/ranking/{ref}", shared.InTenant(s.moveInRanking))
	mux.HandleFunc("GET /api/v1/portfolio/areas", shared.InTenant(shared.InternalOnly(s.getAreas)))
	mux.HandleFunc("PUT /api/v1/portfolio/settings", shared.InTenant(s.updatePortfolioSettings))
	mux.HandleFunc("GET /api/v1/elements/{ref}/outcome", shared.InTenant(s.outcome))
	mux.HandleFunc("POST /api/v1/elements/{ref}/outcome", shared.InTenant(s.outcome))
	mux.HandleFunc("GET /api/v1/portfolio/checkpoints", shared.InTenant(s.myCheckpoints))
}
