package organization

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/org-units", shared.InTenant(s.listOrgUnits))
	mux.HandleFunc("POST /api/v1/org-units", shared.InTenant(s.createOrgUnit))
	mux.HandleFunc("GET /api/v1/members", shared.InTenant(s.listMembers))
}
