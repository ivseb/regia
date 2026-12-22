// Package routes raccoglie i modi di registrare una rotta che il generatore deve saper leggere.
package routes

import (
	"net/http"

	"regia/internal/api/shared"
)

// Il documento porta sempre lo schema dei problemi: il pacchetto di un'area lo importa.
var _ shared.Problem

type server struct{}

// list elenca le cose.
func (s *server) list(http.ResponseWriter, *http.Request) {}

// status cambia lo stato di una cosa. È una fabbrica: lo stesso gestore su più rotte, con un
// parametro diverso.
func (s *server) status(string) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}

func wrap(h http.HandlerFunc) http.HandlerFunc { return h }

func (s *server) register(mux *http.ServeMux) {
	b := "/api/v1/things"
	mux.HandleFunc("GET "+b, wrap(s.list))
	mux.HandleFunc("POST "+b+"/{id}/close", wrap(s.status("closed")))
	mux.HandleFunc("GET "+b+"/{rest...}", s.list)
	mux.HandleFunc("PUT "+b+"/{rest...}", s.list)
	moving := "/api/v1/moving"
	moving += "/x"
	mux.HandleFunc("GET "+moving, s.list)
	mux.HandleFunc("GET /api/v1/inline", wrap(func(http.ResponseWriter, *http.Request) {}))
}
