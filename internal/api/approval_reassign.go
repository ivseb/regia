package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Riassegnazione di un passo di approvazione fermo (configurazione delegata, seconda ondata):
// chi amministra l'iter sposta un passo aperto su una persona precisa, con motivazione
// (approval.Service.Reassign, internal/engine/approval/riassegna.go).
func (s *Server) approvalReassignRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/approvals/steps/{id}/reassign", inTenant(s.reassignStep))
}

func (s *Server) reassignStep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.approvals.Reassign(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.MemberID, in.Reason)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
