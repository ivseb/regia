package grc

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.manageableComplianceRoutes(mux)
}

// RegisterControls collega i controlli di conformità.
func RegisterControls(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.grcRoutes(mux)
}
