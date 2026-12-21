package projects

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.projectRoutes(mux)
	s.openConditionsRoutes(mux) // condizioni dell'approvazione aperte (Sintesi, Panoramica)
}
