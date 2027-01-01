package todo

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/todo/internal/todosql"
)

// businessRoles sono i ruoli che decidono su una richiesta riportata al business, con chi l'ha aperta: gli stessi che
// la decisione accetta (modulo sendback).
var businessRoles = []string{"requester", "sponsor", "business_owner"}

// HeldProjects elenca i progetti aperti in cui il membro ha un ruolo senza guidarli, i più fermi per primi.
func HeldProjects(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return todosql.New(tx).HeldProjects(ctx, memberID)
}

// OpenReturns dà le richieste tornate al business su cui il membro può decidere, dalla più vecchia.
func OpenReturns(ctx context.Context, tx pgx.Tx, memberID string) ([]Item, error) {
	if memberID == "" {
		return nil, nil
	}
	rows, err := todosql.New(tx).OpenReturns(ctx, todosql.OpenReturnsParams{MemberID: memberID, Roles: businessRoles})
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(rows))
	for i, r := range rows {
		since := r.CreatedAt
		kind := "return_decide"
		if r.Outcome == "close_proposed" {
			kind = "close_decide"
		}
		out[i] = Item{Kind: kind, ID: r.ID, Key: r.Key, Title: r.Title, State: r.State, Note: r.Reason, By: r.By, Since: &since,
			Context: r.ProjectTitle, ContextKey: r.ProjectKey, ContextID: r.ProjectID}
	}
	return out, nil
}
