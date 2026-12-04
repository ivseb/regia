package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

// «Prepara le vulnerabilità» (internal/modules/devsecops/prepare.go): per ogni applicazione con
// servizi, la lista di controllo di quello che manca perché Regia veda e governi le sue
// vulnerabilità. Chi legge le vulnerabilità la vede; i collegamenti verso la configurazione li
// mostra l'interfaccia solo a chi può (can_connect, can_policy, can_actions, can_token).
// Filtro: team (id del team owner, "none" per le applicazioni senza team).

func (s *Server) dsoVulnPrepare(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*devsecops.PrepareView, error) {
		return s.dso.PrepareVulns(r.Context(), tx, actorOf(r, p), devsecops.PrepareFilter{Team: r.URL.Query().Get("team")})
	})
}
