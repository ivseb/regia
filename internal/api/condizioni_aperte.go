package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// Condizioni dell'approvazione non ancora soddisfatte (rifiniture dopo la quarta ondata): la Sintesi della
// richiesta e la Panoramica del progetto le mostrano; «Avvia l'esecuzione» chiede conferma e motivazione
// (projects/condizioni_avvio.go).
//
//	GET /api/v1/elements/{ref}/open-conditions → {items: [condizione con la sua richiesta]}

func (s *Server) condizioniAperteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/open-conditions", inTenant(s.openConditions))
}

func (s *Server) openConditions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string][]projects.OpenCondition, error) {
		items, err := s.proj.OpenConditions(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string][]projects.OpenCondition{"items": items}, err
	})
}
