package api

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

// Il budget nella Sintesi della richiesta:
//   - l'avviso «budget non approvato» quando la richiesta è (o è stata) in approvazione con un budget
//     che non è approvato, o ha una proposta di budget ferma in bozza o inviata;
//   - nella decisione, stima, importo approvato e budget affiancati: chi decide vede subito se i numeri
//     tornano;
//   - per chi amministra il processo, il controllo «serve il budget approvato» da accendere, spegnere o
//     cambiare (engine.SetBudgetCheck), con la rotta POST /api/v1/elements/{ref}/budget-check.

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

func (s *Server) schedaBudgetRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/elements/{ref}/budget-check", inTenant(s.setBudgetCheck))
}

func (s *Server) setBudgetCheck(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Mode string `json:"mode"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var out *engine.BudgetCheck
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.eng.SetBudgetCheck(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Mode, i18n.Lang(r.Context()))
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// summaryBudget aggiunge alla Sintesi lo stato del budget, i numeri della decisione e il controllo.
func (s *Server) summaryBudget(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *requestSummaryOut,
	apr []approval.RequestView, estimate *int64, closed bool) error {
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
	b.Warning = !closed && !st.Approved && (inApproval || st.State == demand.BudgetDraft || st.State == demand.BudgetSubmitted)
	out.Budget = b
	if b.Warning {
		out.Missing = append(out.Missing, SummaryAction{Kind: "budget_unapproved", Detail: st.State, Remedy: &engine.Remedy{Kind: "budget"}})
	}
	// La stima è salita oltre l'importo approvato: serve una nuova approvazione.
	if !closed && approved != nil && estimate != nil && *estimate > *approved {
		out.Missing = append(out.Missing, SummaryAction{Kind: "estimate_over", Count: int(*estimate - *approved), Tab: "dettagli"})
	}
	if out.Decision != nil {
		out.Decision.EstimateCents, out.Decision.ApprovedCents = estimate, approved
		out.Decision.BudgetCents, out.Decision.BudgetState = b.TotalCents, st.State
	}
	if !closed {
		if out.BudgetCheck, err = s.eng.BudgetCheckOf(ctx, tx, actor, el); err != nil {
			return err
		}
	}
	return nil
}
