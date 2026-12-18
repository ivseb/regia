package demand

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// PendingBudget è una proposta di budget non ancora approvata.
type PendingBudget struct {
	TotalCents int64  `json:"total_cents"`
	Year       string `json:"year"`  // nome dell'esercizio
	State      string `json:"state"` // bozza | inviato
}

// PendingBudgetOf legge la proposta più recente in bozza o inviata (dell'elemento, poi delle richieste
// d'origine di un progetto), nil se non c'è.
func PendingBudgetOf(ctx context.Context, tx pgx.Tx, elementID string) (*PendingBudget, error) {
	var p PendingBudget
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
	p.State = BudgetDraft
	if status == "submitted" {
		p.State = BudgetSubmitted
	}
	return &p, nil
}

// LatestBudgetTotal dà il totale delle righe del budget più recente dell'elemento (non forecast e non sostituito);
// zero se non c'è.
func LatestBudgetTotal(ctx context.Context, tx pgx.Tx, elementID string) (int64, error) {
	var total int64
	err := tx.QueryRow(ctx, `select coalesce(sum(l.amount_cents), 0) from budget_lines l where l.budget_id = (
		select b.id from budgets b where b.element_id = $1 and b.kind <> 'forecast' and b.status <> 'superseded'
		order by b.version desc, b.created_at desc limit 1)`, elementID).Scan(&total)
	return total, err
}
