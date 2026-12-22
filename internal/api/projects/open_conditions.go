package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

func (s *Server) openConditionsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/open-conditions", shared.InTenant(s.openConditions))
}

// openConditions elenca le condizioni dell'approvazione non ancora soddisfatte di una richiesta o delle richieste di un progetto; per gli altri tipi di elemento l'elenco è vuoto.
func (s *Server) openConditions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (itemsOut[projects.OpenCondition], error) {
		items, err := s.Projects.OpenConditions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemList(items), err
	})
}
