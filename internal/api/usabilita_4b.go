package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
)

// Passaggio di consegne alla sospensione,
// eliminazione degli elementi di catalogo senza storia e archiviazione dei team, spazi
// documentali archiviati.
func (s *Server) usabilita4bRoutes(mux *http.ServeMux) {
	s.handoverRoutes(mux)
	s.elementDeletionRoutes(mux)
	s.teamArchiveRoutes(mux)
	mux.HandleFunc("GET /api/v1/kb/archived-spaces", inTenant(s.kbArchivedSpaces))
}

// kbArchivedSpaces: gli spazi archiviati che l'attore amministra, per ripristinarli.
func (s *Server) kbArchivedSpaces(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	kbJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.kb.ArchivedSpaces(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}
