package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

// Il budget nella Sintesi della richiesta (verifica di usabilità, N2 e G5):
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
	Pending *sumPending `json:"pending,omitempty"`
}

// sumPending è una proposta di budget non ancora approvata.
type sumPending struct {
	TotalCents int64  `json:"total_cents"`
	Year       string `json:"year"`  // nome dell'esercizio
	State      string `json:"state"` // bozza | inviato
}

// pendingBudget legge la proposta più recente in bozza o inviata (dell'elemento, poi delle richieste
// d'origine di un progetto), nil se non c'è.
func pendingBudget(ctx context.Context, tx pgx.Tx, elementID string) (*sumPending, error) {
	var p sumPending
	var status string
	err := tx.QueryRow(ctx, `with els as (
			select $1::uuid as id
			union
			select pr.request_id from project_requests pr where pr.project_id = $1
		)
		select coalesce(fy.name, ''), b.status, coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
		from budgets b left join fiscal_years fy on fy.tenant_id = b.tenant_id and fy.id = b.fiscal_year_id
		where b.element_id in (select id from els) and b.kind <> 'forecast' and b.status in ('draft', 'submitted')
		order by (b.element_id = $1) desc, b.version desc, b.created_at desc limit 1`, elementID).Scan(&p.Year, &status, &p.TotalCents)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.State = demand.BudgetDraft
	if status == "submitted" {
		p.State = demand.BudgetSubmitted
	}
	return &p, nil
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
	var total int64
	err = tx.QueryRow(ctx, `select coalesce(sum(l.amount_cents), 0) from budget_lines l where l.budget_id = (
		select b.id from budgets b where b.element_id = $1 and b.kind <> 'forecast' and b.status <> 'superseded'
		order by b.version desc, b.created_at desc limit 1)`, el.ID).Scan(&total)
	if err != nil {
		return err
	}
	if st.State != demand.BudgetNone {
		b.TotalCents = &total
	}
	if st.Approved {
		if b.Pending, err = pendingBudget(ctx, tx, el.ID); err != nil {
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
	// La stima è salita oltre l'importo approvato: serve una nuova approvazione (G5).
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
