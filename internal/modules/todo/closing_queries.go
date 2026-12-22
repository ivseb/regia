package todo

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/todo/internal/todosql"
)

// ClosureAsk è la richiesta di chiusura di un richiedente ancora senza risposta.
type ClosureAsk struct {
	ID, ElementID, Key, Title, State, By, Reason string
	At                                           time.Time
}

// ClosureAsks legge le richieste di chiusura senza risposta delle richieste in cui il membro è demand manager;
// con asAdmin anche quelle delle richieste senza nessun demand manager.
func ClosureAsks(ctx context.Context, tx pgx.Tx, memberID string, asAdmin bool) ([]ClosureAsk, error) {
	rows, err := todosql.New(tx).ClosureAsks(ctx, todosql.ClosureAsksParams{MemberID: memberID, AsAdmin: asAdmin})
	if err != nil {
		return nil, err
	}
	out := make([]ClosureAsk, len(rows))
	for i, r := range rows {
		out[i] = ClosureAsk{ID: r.ID, ElementID: r.ElementID, Key: r.Key, Title: r.Title, State: r.State, By: r.RequestedBy, Reason: r.Reason, At: r.CreatedAt}
	}
	return out, nil
}
