package demand

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
)

type proposedSponsorDTO struct {
	Proposal *demand.ProposedSponsor `json:"proposal"`
}

// proposedSponsor dice chi l'organigramma suggerisce come sponsor per l'unità che chiede (parametro unit).
func (s *Server) proposedSponsor(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (proposedSponsorDTO, error) {
		found, err := demand.ProposeSponsor(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("unit"))
		return proposedSponsorDTO{found}, err
	})
}
