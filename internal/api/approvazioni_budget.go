package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Le righe del budget per chi lo decide (verifica di usabilità, G6):
//
//	GET /api/v1/approvals/steps/{id}/budget → {budget, previous, changes}
//
// Lo sponsor che approva un budget non ha il permesso della finanza (GET /finance/budgets risponde
// 403): da qui vede le righe e il confronto con la versione precedente, ma solo se può decidere il
// passo, l'ha deciso o ha chiesto l'approvazione (approval.StepRequest). Le righe del budget non sono
// dati riservati della finanza (lo sono tariffe e voci di costo): la transazione resta senza app.finance.
func (s *Server) approvalBudgetRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/approvals/steps/{id}/budget", inTenant(s.approvalStepBudget))
}

func (s *Server) approvalStepBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *finance.BudgetReview
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		actor := actorOf(r, p)
		reqID, subject, ok, err := s.approvals.StepRequest(r.Context(), tx, actor, r.PathValue("id"))
		if err != nil {
			return err
		}
		if !ok && !p.Can("finance.read") {
			return engine.ErrForbidden
		}
		if subject != "budget" {
			return engine.ErrNotFound
		}
		out, err = s.fin.BudgetForApproval(r.Context(), tx, actor, reqID)
		if err != nil {
			return err
		}
		// «Importo approvato»: lo indica chi decide l'ultimo passo (finance.SetApprovedAmount, G9).
		if _, _, last, derr := s.approvals.DecidingLastStep(r.Context(), tx, actor, r.PathValue("id")); derr == nil {
			out.CanSetAmount = last && out.Budget.Status == "submitted"
		}
		return nil
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
