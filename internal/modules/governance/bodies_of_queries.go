package governance

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/governance/internal/govsql"
)

// BodyRole è un organo in cui il membro siede, con il suo posto più alto (chair, secretary, member).
type BodyRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Role string `json:"role"`
}

// BodiesOfMember elenca gli organi attivi in cui il membro siede (anche tramite un gruppo), con il posto
// più alto, dal presidente al membro e poi per nome.
func BodiesOfMember(ctx context.Context, tx pgx.Tx, memberID string) ([]BodyRole, error) {
	rows, err := govsql.New(tx).BodiesOfMember(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]BodyRole, len(rows))
	for i, r := range rows {
		out[i] = BodyRole(r)
	}
	return out, nil
}
