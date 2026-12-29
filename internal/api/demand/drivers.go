package demand

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
)

type driversDTO struct {
	Items demand.Drivers `json:"items"`
}

// driverRoutes: le motivazioni fra cui sceglie chi apre una richiesta.
func (s *Server) driverRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/demand/drivers", shared.InTenant(s.listDrivers))
	mux.HandleFunc("PUT /api/v1/demand/drivers", shared.InTenant(s.setDrivers))
}

// listDrivers elenca le motivazioni dell'organizzazione, con quelle tolte in fondo.
func (s *Server) listDrivers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (driversDTO, error) {
		items, err := demand.ListDrivers(r.Context(), tx)
		return driversDTO{items}, err
	})
}

// setDrivers sostituisce le motivazioni: ordine, nomi, nuove e tolte.
func (s *Server) setDrivers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in driversDTO
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (driversDTO, error) {
		items, err := s.Demand.SetDrivers(r.Context(), tx, shared.ActorOf(r, p), in.Items)
		return driversDTO{items}, err
	})
}
