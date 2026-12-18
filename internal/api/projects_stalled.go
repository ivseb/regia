package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// Parti del progetto ferme a un cancello di fase (modules/projects/parts_stalled.go):
//
//	GET /api/v1/projects/{ref}/held-parts   quante parti non avviate aspettano un cancello, e di quale fase
func (s *Server) projectHeldRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/projects/{ref}/held-parts", inTenant(s.projectHeldParts))
}

func (s *Server) projectHeldParts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.HeldParts, error) {
		return s.proj.HeldParts(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}
