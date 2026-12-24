package todo

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/todo/internal/todosql"
)

// CancelledProjectCandidate è una richiesta del membro il cui progetto è stato annullato. Unattended: un gruppo che ha
// un ruolo sulla richiesta è vuoto; si calcola solo per chi amministra.
type CancelledProjectCandidate struct {
	ID, ProjectID, ProjectKey, ProjectTitle string
	Unattended                              bool
}

// CancelledProjectCandidates legge le richieste del membro collegate a un progetto annullato, le più
// ferme per prime.
func CancelledProjectCandidates(ctx context.Context, tx pgx.Tx, who Stakeholder) ([]CancelledProjectCandidate, error) {
	rows, err := todosql.New(tx).CancelledProjectCandidates(ctx, todosql.CancelledProjectCandidatesParams{MemberID: who.MemberID, EmptyGroups: who.EmptyGroups})
	if err != nil {
		return nil, err
	}
	out := make([]CancelledProjectCandidate, len(rows))
	for i, r := range rows {
		out[i] = CancelledProjectCandidate(r)
	}
	return out, nil
}
