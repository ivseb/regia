package devsecops

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// DevSecOps, rimedi: le vulnerabilità da correggere raggruppate per intervento
// (internal/modules/devsecops/vulns/remedies.go). Stessi filtri dell'elenco, ambiente compreso.
func (s *Server) remedyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/vuln/remedies", shared.Reads(rbac.VulnRead, s.vulnRemedies))
}

// vulnRemedies raggruppa le vulnerabilità da correggere per rimedio, con gli stessi filtri dell'elenco
// (applicazione, team, gravità, ambiente, testo).
func (s *Server) vulnRemedies(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Remedies(r.Context(), tx, shared.ActorOf(r, p), VulnFilter(r, p))
	})
}
