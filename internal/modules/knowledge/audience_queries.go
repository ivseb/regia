package knowledge

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/knowledge/internal/knowledgesql"
)

// AudienceOption è un gruppo o un ruolo da scegliere come pubblico di una campagna di lettura.
type AudienceOption struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Members int    `json:"members,omitempty"`
}

// AudienceGroups elenca i gruppi con il numero di persone effettive.
func AudienceGroups(ctx context.Context, tx pgx.Tx) ([]AudienceOption, error) {
	rows, err := knowledgesql.New(tx).AudienceGroups(ctx)
	if err != nil {
		return nil, err
	}
	groups := make([]AudienceOption, len(rows))
	for i, r := range rows {
		groups[i] = AudienceOption{ID: r.ID, Name: r.Name, Members: int(r.Members)}
	}
	return groups, nil
}

// AudienceRoles elenca i ruoli.
func AudienceRoles(ctx context.Context, tx pgx.Tx) ([]AudienceOption, error) {
	rows, err := knowledgesql.New(tx).AudienceRoles(ctx)
	if err != nil {
		return nil, err
	}
	roles := make([]AudienceOption, len(rows))
	for i, r := range rows {
		roles[i] = AudienceOption{ID: r.ID, Name: r.Name}
	}
	return roles, nil
}
