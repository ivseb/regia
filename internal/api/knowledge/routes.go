package knowledge

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.wikiRoutes(mux)
	s.usabilita4bRoutes(mux)
}

// RegisterDetails collega le rotte che richiedono i servizi inizializzati dal server.
func RegisterDetails(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.knowledgeRoutes(mux)
}
