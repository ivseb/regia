package architecture

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("GET /api/v1/teams", shared.InTenant(s.listTeams))
	mux.HandleFunc("POST /api/v1/teams", s.teamWriter(s.createTeam))
	mux.HandleFunc("PATCH /api/v1/teams/{id}", s.teamWriter(s.updateTeam))
	s.criticalityRoutes(mux)
	mux.HandleFunc("GET /api/v1/architecture/assets", shared.InTenant(shared.InternalOnly(s.listAssets)))
	mux.HandleFunc("POST /api/v1/architecture/assets", shared.InTenant(s.createAsset))
	mux.HandleFunc("POST /api/v1/architecture/assets/{id}/components", shared.InTenant(s.addComponent))
	mux.HandleFunc("DELETE /api/v1/architecture/assets/{id}/components/{app}", shared.InTenant(s.removeComponent))
	mux.HandleFunc("GET /api/v1/architecture/applications", shared.InTenant(s.listApplications))
	mux.HandleFunc("POST /api/v1/architecture/applications", shared.InTenant(s.createApplication))
	mux.HandleFunc("POST /api/v1/architecture/applications/import", shared.InTenant(s.importApplications))
	mux.HandleFunc("PATCH /api/v1/architecture/applications/{id}", shared.InTenant(s.updateApplication))
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/analysis", shared.InTenant(s.analysis))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/assets", shared.InTenant(s.citeAsset))
	mux.HandleFunc("DELETE /api/v1/demand/requests/{ref}/assets/{asset}", shared.InTenant(s.unciteAsset))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/impacts", shared.InTenant(s.createImpact))
	mux.HandleFunc("PUT /api/v1/demand/requests/{ref}/impacts/order", shared.InTenant(s.reorderImpacts))
	mux.HandleFunc("PATCH /api/v1/impacts/{id}", shared.InTenant(s.updateImpact))
}

// RegisterDetails collega le rotte che richiedono i servizi inizializzati dal server.
func RegisterDetails(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	s.eaRoutes(mux)
}
