package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
)

// Portale: la richiesta tornata in bozza si modifica con il modulo del portale (verifica di usabilità B4) e
// lo sponsor si sceglie tra le persone (G17).
func (s *Server) portalEditRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/portal/requests/{ref}", inTenant(s.updatePortalRequest))
	mux.HandleFunc("GET /api/v1/portal/people", inTenant(s.portalPeople))
}

func (s *Server) updatePortalRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.PortalEditInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.report.UpdatePortalRequest(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) portalPeople(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.report.PortalPeople(r.Context(), tx, actorOf(r, p), r.URL.Query().Get("q"))
		return map[string]any{"items": items}, err
	})
}
