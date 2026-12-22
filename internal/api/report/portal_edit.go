package report

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
)

// Portale: la richiesta tornata in bozza si modifica con il modulo del portale e
// lo sponsor si sceglie tra le persone.
func (s *Server) portalEditRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/portal/requests/{ref}", shared.InTenant(s.updatePortalRequest))
	mux.HandleFunc("GET /api/v1/portal/people", shared.InTenant(s.portalPeople))
}

// updatePortalRequest salva le modifiche del richiedente alla sua richiesta in bozza.
// Valgono gli stessi controlli dell'invio dal portale; inviare la richiesta è un passaggio a parte.
func (s *Server) updatePortalRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.PortalEditInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Report.UpdatePortalRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// portalPeople cerca per nome le persone che possono fare da sponsor di una richiesta del portale (al massimo 20).
func (s *Server) portalPeople(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Report.PortalPeople(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("q"))
		return portalPeopleList{Items: items}, err
	})
}
