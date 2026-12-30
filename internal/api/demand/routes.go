package demand

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.involveRoutes(mux)
	s.tabRoutes(mux)
	s.requestPathRoutes(mux)
	s.questionRoutes(mux)
	s.driverRoutes(mux)
	s.citedAppRoutes(mux)
	mux.HandleFunc("GET /api/v1/demand/sponsor", shared.InTenant(s.proposedSponsor))
	s.estimatesAwaitedRoutes(mux) // stime attese dai team, con il sollecito (expected_estimates.go)
	mux.HandleFunc("POST /api/v1/demand/requests", shared.InTenant(s.createRequest))
	mux.HandleFunc("PATCH /api/v1/demand/requests/{id}", shared.InTenant(s.updateRequest))
}
