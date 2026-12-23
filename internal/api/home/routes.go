package home

import (
	"net/http"

	"regia/internal/api/shared"
)

// Server collega i gestori dell’area allo stato condiviso dell’istanza HTTP.
type Server struct{ *shared.State }

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/home", shared.InTenant(s.home))
	mux.HandleFunc("PUT /api/v1/home", shared.InTenant(s.saveHome))
	mux.HandleFunc("GET /api/v1/charts/data", shared.InTenant(s.chartData))
}
