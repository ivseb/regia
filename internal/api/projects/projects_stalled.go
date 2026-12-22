package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// Parti del progetto ferme a un cancello di fase (modules/projects/gates/parts_stalled.go):
//
//	GET /api/v1/projects/{ref}/held-parts   quante parti non avviate aspettano un cancello, e di quale fase
func (s *Server) projectHeldRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/projects/{ref}/held-parts", shared.InTenant(s.projectHeldParts))
}

// projectHeldParts conta le parti del progetto ferme a un cancello di fase non approvato e dice di quale fase; senza parti ferme restituisce zero.
func (s *Server) projectHeldParts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.HeldParts, error) {
		return s.Projects.HeldParts(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}
