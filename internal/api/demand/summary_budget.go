package demand

import (
	"context"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

// sumBudget è il budget della richiesta come lo legge la Sintesi.
type sumBudget struct {
	demand.BudgetState
	// TotalCents: il totale della versione più recente (nil senza budget).
	TotalCents *int64 `json:"total_cents"`
	// Warning: il budget non è approvato e la richiesta è (o è stata) in approvazione, o la proposta è ferma.
	Warning bool `json:"warning"`
	// Pending: accanto a un budget approvato, la proposta in preparazione (bozza o inviata), per
	// esempio quella dell'esercizio successivo. La vista breve mostra l'importo approvato
	// (approved_cents) e, a parte, «in preparazione per il 2027: X»: non più la bozza come approvata.
	Pending *demand.PendingBudget `json:"pending,omitempty"`
}

func (s *Server) budgetTabRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/elements/{ref}/budget-check", shared.InTenant(s.setBudgetCheck))
}

// setBudgetCheck imposta come il processo controlla il budget della richiesta.
func (s *Server) setBudgetCheck(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in budgetCheckInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.BudgetCheck
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.SetBudgetCheck(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Mode, i18n.Lang(r.Context()))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// approvalProgress dice se la richiesta è in approvazione (in corso o già approvata) e con quale importo è stata approvata; contano solo le approvazioni del cancello di fase.
func approvalProgress(apr []approval.RequestView) (bool, *int64) {
	inApproval := false
	var approved *int64
	for _, a := range apr {
		if a.Subject != "" && a.Subject != "stage_gate" {
			continue
		}
		if a.Status == "pending" || a.Status == "approved" || a.Status == "approved_with_conditions" {
			inApproval = true
		}
		if approved == nil && (a.Status == "approved" || a.Status == "approved_with_conditions") {
			approved = a.AmountCents
		}
	}
	return inApproval, approved
}

// summaryBudget aggiunge alla Sintesi lo stato del budget, i numeri della decisione e il controllo.
func (s *Server) summaryBudget(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *requestSummaryOut,
	apr []approval.RequestView, dv *demand.View, closed bool) error {
	estimate, basis := dv.EstimateHighCents, demand.EstimateBasis{LowCents: dv.EstimateLowCents, HighCents: dv.EstimateHighCents}
	st, err := demand.BudgetStateOf(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	b := &sumBudget{BudgetState: st}
	total, err := demand.LatestBudgetTotal(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	if st.State != demand.BudgetNone {
		b.TotalCents = &total
	}
	if st.Approved {
		if b.Pending, err = demand.PendingBudgetOf(ctx, tx, el.ID); err != nil {
			return err
		}
	}
	inApproval, approved := approvalProgress(apr)
	b.Warning = !closed && !st.Approved && (inApproval || st.State == demand.BudgetDraft || st.State == demand.BudgetSubmitted)
	out.Budget = b
	if b.Warning {
		out.Missing = append(out.Missing, SummaryAction{Kind: "budget_unapproved", Detail: st.State, Remedy: &engine.Remedy{Kind: "budget"}})
	}
	budget, err := demand.ApprovedBudget(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	switch {
	case closed:
	case budget != nil:
		// I soldi decisi possono stare sotto la stima massima; sotto la minima conviene controllare che il lavoro sia stato ridotto.
		if basis.Below(*budget) {
			out.Missing = append(out.Missing, SummaryAction{Kind: "estimate_over_budget", Count: int(*basis.Floor() - *budget), Tab: "details"})
		}
		// Con un budget approvato l'importo firmato prima non conta più.
		approved = nil
	case approved != nil && estimate != nil && *estimate > *approved:
		out.Missing = append(out.Missing, SummaryAction{Kind: "estimate_over", Count: int(*estimate - *approved), Tab: "details"})
	}
	if out.Decision != nil {
		out.Decision.EstimateCents, out.Decision.ApprovedCents = estimate, approved
		out.Decision.BudgetCents, out.Decision.BudgetState = b.TotalCents, st.State
	}
	if !closed {
		if out.BudgetCheck, err = s.Engine.BudgetCheckOf(ctx, tx, actor, el); err != nil {
			return err
		}
	}
	return nil
}
