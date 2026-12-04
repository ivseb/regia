package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
)

// DevSecOps, rimedi: le vulnerabilità da correggere raggruppate per intervento
// (internal/modules/devsecops/remedies.go). Stessi filtri dell'elenco, ambiente compreso.
func (s *Server) remedyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/vuln/remedies", inTenant(s.vulnRemedies))
}

func (s *Server) vulnRemedies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.Remedies(r.Context(), tx, actorOf(r, p), vulnFilter(r, p))
	})
}
