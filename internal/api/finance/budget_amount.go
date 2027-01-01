package finance

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/finance"
	"regia/internal/platform/auth"
)

// Approvare un importo diverso (internal/modules/finance/approved_amount.go):
//
//	PUT /api/v1/approvals/steps/{id}/approved-amount  {approved_cents, reason} → {presented_cents, approved_cents}
//
// Da chiamare prima della decisione dell'ULTIMO passo; vale solo per chi può decidere quel passo. Un importo nullo o
// uguale al presentato toglie l'indicazione; più alto del presentato è rifiutato.
func (s *Server) approvedAmountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/approvals/steps/{id}/approved-amount", shared.InTenant(s.setApprovedAmount))
}

// setApprovedAmount indica l'importo approvato, diverso dal presentato, prima della decisione dell'ultimo passo. Un importo nullo o uguale al presentato toglie l'indicazione; uno più alto, o più basso senza il motivo, è rifiutato.
func (s *Server) setApprovedAmount(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ApprovedCents *int64 `json:"approved_cents"`
		Reason        string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	BudgetJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*finance.ApprovedAmount, error) {
		return s.Finance.SetApprovedAmount(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.ApprovedCents, in.Reason)
	})
}
