package demand

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand/internal/requestsql"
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
	row, err := requestsql.New(tx).PendingBudget(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := PendingBudget{TotalCents: row.TotalCents, Year: row.FiscalYear, State: BudgetDraft}
	if row.Status == "submitted" {
		p.State = BudgetSubmitted
	}
	return &p, nil
}

// LatestBudgetTotal dà il totale delle righe del budget più recente dell'elemento (non forecast e non sostituito);
// zero se non c'è.
func LatestBudgetTotal(ctx context.Context, tx pgx.Tx, elementID string) (int64, error) {
	return requestsql.New(tx).LatestBudgetTotal(ctx, elementID)
}
