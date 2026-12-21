package finance

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance/internal/budgetsql"
)

// Approvare un importo diverso.
//
// «Approvata con condizioni: ridurre a 600 mila» impegnava comunque l'importo presentato. Chi decide l'ULTIMO
// passo della catena (quello che la chiude) può ora indicare, prima della decisione, un importo totale più basso:
// PUT /api/v1/approvals/steps/{id}/approved-amount (SetApprovedAmount) lo scrive sul budget (approved_target_cents).
// Quando la richiesta si chiude con un'approvazione (closeBudget → applyApprovedTarget) le righe si riducono in
// proporzione, arrotondate al centesimo con il resto sull'ultima riga; il totale presentato resta in presented_cents e
// nel registro (budget.reduce) e chi ha preparato il budget riceve l'avviso «budget_reduced». Più alto del presentato
// non si può; con un rifiuto o un rinvio l'indicazione si scarta insieme alla richiesta.

// ApprovedAmount è lo stato dell'importo approvato di un budget in decisione.
type ApprovedAmount struct {
	// PresentedCents: il totale presentato; ApprovedCents: l'importo indicato (nullo = si approva il presentato).
	PresentedCents int64  `json:"presented_cents"`
	ApprovedCents  *int64 `json:"approved_cents"`
}

// SetApprovedAmount indica (o toglie, con cents nullo o uguale al presentato) l'importo totale che si approva.
// Vale solo per chi può decidere il passo in attesa, se è l'ultimo della catena.
func (s *Service) SetApprovedAmount(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string, cents *int64) (*ApprovedAmount, error) {
	reqID, subject, last, err := s.ap.DecidingLastStep(ctx, tx, actor, stepID)
	if err != nil {
		return nil, err
	}
	if subject != subjectBudget {
		return nil, engine.ErrNotFound
	}
	if !last {
		return nil, engine.InvalidCode("validation.finance.approved_amount_not_last", "approved_cents", "l'importo approvato si indica nell'ultimo passo dell'approvazione")
	}
	q := budgetsql.New(tx)
	sub, err := q.SubmittedBudgetForUpdate(ctx, reqID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, total := sub.ID, sub.TotalCents
	out := &ApprovedAmount{PresentedCents: total}
	if cents != nil {
		switch {
		case *cents <= 0:
			return nil, engine.InvalidCode("validation.finance.approved_amount_positive", "approved_cents", "l'importo approvato deve essere maggiore di zero: per non approvare il budget respingilo")
		case *cents > total:
			return nil, engine.InvalidParams("validation.finance.approved_amount_over", "approved_cents",
				map[string]any{"approved": money(*cents), "presented": money(total)},
				"l'importo approvato (%s) non può superare quello presentato (%s)", money(*cents), money(total))
		case *cents < total:
			out.ApprovedCents = cents
		}
	}
	if err := q.SetApprovedTarget(ctx, budgetsql.SetApprovedTargetParams{ID: id, ApprovedTargetCents: out.ApprovedCents}); err != nil {
		return nil, err
	}
	// approved_cents manca dal registro quando si approva il presentato.
	payload := struct {
		PresentedCents    int64  `json:"presented_cents"`
		ApprovalRequestID string `json:"approval_request_id"`
		ApprovedCents     *int64 `json:"approved_cents,omitempty"`
	}{total, reqID, out.ApprovedCents}
	if err := audTyped(ctx, tx, actor, "budget.approved_amount", "budget", id, payload); err != nil {
		return nil, err
	}
	return out, nil
}

// applyApprovedTarget riduce il budget all'importo indicato prima della decisione, se più basso del presentato.
// Va chiamata prima di approve: l'impegno dello stanziamento si verifica sulle righe ridotte.
func (s *Service) applyApprovedTarget(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reqID string) error {
	q := budgetsql.New(tx)
	st, err := q.ApprovedTargetState(ctx, id)
	if err != nil {
		return err
	}
	target, total, elementID, createdBy := st.ApprovedTargetCents, st.TotalCents, st.ElementID, st.CreatedBy
	if target == nil || *target >= total || total <= 0 {
		return nil
	}
	ls, err := lines(ctx, tx, id)
	if err != nil {
		return err
	}
	// Proporzione per riga, arrotondata per difetto al centesimo: il resto va sull'ultima riga.
	var used int64
	for i, l := range ls {
		v := l.AmountCents * *target / total
		if i == len(ls)-1 {
			v = *target - used
		}
		used += v
		if v == l.AmountCents {
			continue
		}
		if err := q.SetLineAmount(ctx, budgetsql.SetLineAmountParams{ID: l.ID, AmountCents: v}); err != nil {
			return err
		}
	}
	if err := q.ReduceBudgetToTarget(ctx, budgetsql.ReduceBudgetToTargetParams{ID: id, PresentedCents: &total}); err != nil {
		return err
	}
	reduce := struct {
		PresentedCents    int64  `json:"presented_cents"`
		ApprovedCents     int64  `json:"approved_cents"`
		ApprovalRequestID string `json:"approval_request_id"`
	}{total, *target, reqID}
	if err := audTyped(ctx, tx, actor, "budget.reduce", "budget", id, reduce); err != nil {
		return err
	}
	if createdBy == nil || *createdBy == actor.MemberID {
		return nil
	}
	title, err := q.ElementTitle(ctx, elementID)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: elementID, ActorID: actor.MemberID, Members: []string{*createdBy}},
		struct {
			Event          string `json:"event"`
			Title          string `json:"title"`
			PresentedCents int64  `json:"presented_cents"`
			ApprovedCents  int64  `json:"approved_cents"`
		}{"budget_reduced", title, total, *target})
	return err
}

// AllocationDecision è lo stanziamento del budget in decisione, per chi decide ma non apre la finanza.
// Solo i numeri del nodo da cui il budget attinge, non l'albero.
type AllocationDecision struct {
	Area        string `json:"area"`
	Allocated   int64  `json:"allocated_cents"`
	Available   int64  `json:"available_cents"`
	Others      int64  `json:"others_cents"`
	Pending     int64  `json:"pending_cents"`
	Distributed int64  `json:"distributed_cents"`
}

// AllocationForDecision legge, in sola lettura e con la visibilità della finanza, il nodo da cui attinge il budget:
// solo se l'attore attende di decidere la sua approvazione (un passo in attesa, o l'organo che lo ha in agenda).
// Per tutti gli altri restituisce nil: la RLS dell'albero (alloc_visible) resta com'è.
func (s *Service) AllocationForDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, budgetID string) (*AllocationDecision, error) {
	if !engine.IsUUID(budgetID) {
		return nil, nil
	}
	links, err := budgetsql.New(tx).SubmittedBudgetLinks(ctx, budgetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	reqID, allocID := links.ApprovalRequestID, links.AllocationID
	if reqID == nil || allocID == nil {
		return nil, nil
	}
	if ok, err := s.ap.AwaitedBy(ctx, tx, actor, *reqID); err != nil || !ok {
		return nil, err
	}
	out := &AllocationDecision{}
	err = withFinance(ctx, tx, func() error {
		// Le stesse somme di ElementAllocations, ma per il nodo del budget (anche se non è quello proposto dall'unità richiedente).
		row, err := budgetsql.New(tx).DecisionAllocation(ctx, budgetsql.DecisionAllocationParams{
			RestrictedLabel: engine.ConfLabel(ctx), BudgetID: budgetID, AllocationID: *allocID})
		out.Area, out.Allocated, out.Distributed, out.Others, out.Pending = row.Area, row.Allocated, row.Distributed, row.Others, row.Pending
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out.Available = out.Allocated - out.Distributed - out.Others
	return out, nil
}
