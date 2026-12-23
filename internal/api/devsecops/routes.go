package devsecops

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.githubRoutes(mux)
	s.gitlabRoutes(mux)
	s.giteaRoutes(mux)
	s.servicenowRoutes(mux)
	s.almRoutes(mux)
	s.sonarRoutes(mux)
	s.devsecopsRoutes(mux)
	s.gateRoutes(mux)
	s.changeCalendarRoutes(mux)
	s.doraRoutes(mux)
	s.releaseRoutes(mux)
	s.vulnRoutes(mux)
	s.envRoutes(mux)
	s.boardRoutes(mux)
	s.devsecopsFixRoutes(mux)
	s.devsecopsOpsRoutes(mux)
	s.devsecopsCampaignRoutes(mux)
	s.policyRoutes(mux)
	s.postureRoutes(mux)
	s.reachRoutes(mux)
	s.connectionRoutes(mux)
}
