package admin

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.adminRoutes(mux)
	s.simulateRoutes(mux) // simulare un utente (impersonate.go)
}
