package setup

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("POST /api/v1/auth/setup", s.initialSetup)
	s.setupRoutes(mux)
	s.pathRoutes(mux)
}
