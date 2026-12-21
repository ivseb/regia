package knowledge

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	architecturehttp "regia/internal/api/architecture"
	elementshttp "regia/internal/api/elements"
	handoverhttp "regia/internal/api/handover"
	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

// Passaggio di consegne alla sospensione,
// eliminazione degli elementi di catalogo senza storia e archiviazione dei team, spazi
// documentali archiviati.
func (s *Server) usabilita4bRoutes(mux *http.ServeMux) {
	(&handoverhttp.Server{State: s.State}).HandoverRoutes(mux)
	(&elementshttp.Server{State: s.State}).ElementDeletionRoutes(mux)
	(&architecturehttp.Server{State: s.State}).TeamArchiveRoutes(mux)
	mux.HandleFunc("GET /api/v1/kb/archived-spaces", shared.InTenant(s.kbArchivedSpaces))
}

// kbArchivedSpaces: gli spazi archiviati che l'attore amministra, per ripristinarli.
func (s *Server) kbArchivedSpaces(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	KbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Knowledge.ArchivedSpaces(r.Context(), tx, shared.ActorOf(r, p))
		return map[string]any{"items": items}, err
	})
}
