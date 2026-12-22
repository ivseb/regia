package devsecops

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

// dsoVulnPrepare calcola la lista di controllo per preparare le applicazioni con servizi alla gestione delle
// vulnerabilità, filtrabile per team.
func (s *Server) dsoVulnPrepare(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*devsecops.PrepareView, error) {
		return s.DevSecOps.PrepareVulns(r.Context(), tx, shared.ActorOf(r, p), devsecops.PrepareFilter{Team: r.URL.Query().Get("team")})
	})
}
