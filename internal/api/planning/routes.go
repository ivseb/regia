package planning

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/plan", shared.InTenant(s.getPlan))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/plan/auto", shared.InTenant(s.autoPlan))
	mux.HandleFunc("PUT /api/v1/demand/requests/{ref}/schedule", shared.InTenant(s.shiftRequest))
	mux.HandleFunc("PUT /api/v1/impacts/{id}/schedule", shared.InTenant(s.schedule))
	mux.HandleFunc("GET /api/v1/demand/roadmap", shared.InTenant(s.roadmap))
	mux.HandleFunc("GET /api/v1/teams/load", shared.InTenant(s.teamLoad))
}
