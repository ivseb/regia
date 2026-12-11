package finance

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
)

// Approvare un importo diverso (simulazione Voltaria, G9).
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
	var id string
	var total int64
	if err := tx.QueryRow(ctx, `select b.id::text, coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
		from budgets b where b.approval_request_id = $1 and b.status = 'submitted' for update`, reqID).Scan(&id, &total); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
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
	if _, err := tx.Exec(ctx, "update budgets set approved_target_cents = $2 where id = $1", id, out.ApprovedCents); err != nil {
		return nil, err
	}
	payload := map[string]any{"presented_cents": total, "approval_request_id": reqID}
	if out.ApprovedCents != nil {
		payload["approved_cents"] = *out.ApprovedCents
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "budget.approved_amount", EntityType: "budget", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return nil, err
	}
	return out, nil
}

// applyApprovedTarget riduce il budget all'importo indicato prima della decisione, se più basso del presentato.
// Va chiamata prima di approve: l'impegno dello stanziamento si verifica sulle righe ridotte.
func (s *Service) applyApprovedTarget(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reqID string) error {
	var target *int64
	var total int64
	var elementID string
	var createdBy *string
	if err := tx.QueryRow(ctx, `select b.approved_target_cents, b.element_id::text, b.created_by::text,
		coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0) from budgets b where b.id = $1`, id).
		Scan(&target, &elementID, &createdBy, &total); err != nil {
		return err
	}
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
		if _, err := tx.Exec(ctx, "update budget_lines set amount_cents = $2 where id = $1", l.ID, v); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, "update budgets set presented_cents = $2, approved_target_cents = null where id = $1", id, total); err != nil {
		return err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "budget.reduce", EntityType: "budget", EntityID: id, ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"presented_cents": total, "approved_cents": *target, "approval_request_id": reqID}}); err != nil {
		return err
	}
	if createdBy == nil || *createdBy == actor.MemberID {
		return nil
	}
	var title string
	if err := tx.QueryRow(ctx, "select title from elements where id = $1", elementID).Scan(&title); err != nil {
		return err
	}
	_, err = notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: elementID, ActorID: actor.MemberID, Members: []string{*createdBy},
		Payload: map[string]any{"event": "budget_reduced", "title": title, "presented_cents": total, "approved_cents": *target}})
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
	var reqID, allocID *string
	if err := tx.QueryRow(ctx, "select approval_request_id::text, allocation_id::text from budgets where id = $1 and status = 'submitted'", budgetID).Scan(&reqID, &allocID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if reqID == nil || allocID == nil {
		return nil, nil
	}
	if ok, err := s.ap.AwaitedBy(ctx, tx, actor, *reqID); err != nil || !ok {
		return nil, err
	}
	out := &AllocationDecision{}
	err := withFinance(ctx, tx, func() error {
		// Le stesse somme di ElementAllocations, ma per il nodo del budget (anche se non è quello proposto dall'unità richiedente).
		return tx.QueryRow(ctx, `select coalesce(u.name, `+engine.ConfName(ctx, "e", "nullif(coalesce(e.ref, ''), '')")+`, nullif(a.name, ''), 'Plafond'),
				coalesce((select sum(m.amount_cents) from budget_movements m where m.allocation_id = a.id), 0),
				coalesce((select sum(m.amount_cents) from budget_movements m join budget_allocations c on c.tenant_id = m.tenant_id and c.id = m.allocation_id
				          where c.parent_id = a.id), 0),
				coalesce((select sum(`+effLine+`) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
				          where b.allocation_id = a.id and b.status = 'approved' and b.kind <> 'forecast' and b.id::text <> $2
				            and not exists (select 1 from budgets me where me.id::text = $2 and me.element_id = b.element_id and me.fiscal_year_id = b.fiscal_year_id)
				            and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))), 0),
				coalesce((select sum(`+effLine+`) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
				          where b.allocation_id = a.id and b.status = 'submitted' and b.kind <> 'forecast' and b.id::text <> $2
				            and not exists (select 1 from budgets me where me.id::text = $2 and me.element_id = b.element_id and me.fiscal_year_id = b.fiscal_year_id)
				            and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))), 0)
			from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
			left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
			left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
			where a.id::text = $1`, *allocID, budgetID).Scan(&out.Area, &out.Allocated, &out.Distributed, &out.Others, &out.Pending)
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
