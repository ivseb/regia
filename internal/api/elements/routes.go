package elements

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.stakeholderRoutes(mux)
	mux.HandleFunc("GET /api/v1/types/{key}", shared.InTenant(s.getType))
	mux.HandleFunc("GET /api/v1/elements", shared.InTenant(s.search))
	mux.HandleFunc("GET /api/v1/elements/{ref}", shared.InTenant(s.getElement))
	mux.HandleFunc("PATCH /api/v1/elements/{id}", shared.InTenant(s.updateElement))
	mux.HandleFunc("POST /api/v1/elements/{id}/transitions", shared.InTenant(s.transition))
	mux.HandleFunc("GET /api/v1/elements/{id}/activity", shared.InTenant(s.activity))
	mux.HandleFunc("PUT /api/v1/elements/{id}/confidential", shared.InTenant(s.setConfidential))
}

// RegisterFields collega campi, tipi e collegamenti degli elementi.
func RegisterFields(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.fieldsRoutes(mux)
	s.typesRoutes(mux)
	mux.HandleFunc("GET /api/v1/query/suggest", shared.InTenant(s.querySuggest))
	mux.HandleFunc("GET /api/v1/query/fields", shared.InTenant(s.queryFields))
}
