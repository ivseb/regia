package admin

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
)

// GroupChoice è un gruppo tra cui scegliere (esclusi quelli di sistema), con il numero dei membri.
type GroupChoice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Members int    `json:"members"`
}

// DirectGroupChoices elenca i gruppi con i soli membri diretti, per nome.
func DirectGroupChoices(ctx context.Context, tx pgx.Tx) ([]GroupChoice, error) {
	rows, err := membersql.New(tx).DirectGroupChoices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]GroupChoice, len(rows))
	for i, r := range rows {
		out[i] = GroupChoice{ID: r.ID, Name: r.Name, Members: int(r.Members)}
	}
	return out, nil
}

// EffectiveGroupChoices elenca i gruppi con i membri effettivi (sottogruppi compresi), per nome senza badare alle maiuscole.
func EffectiveGroupChoices(ctx context.Context, tx pgx.Tx) ([]GroupChoice, error) {
	rows, err := membersql.New(tx).EffectiveGroupChoices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]GroupChoice, len(rows))
	for i, r := range rows {
		out[i] = GroupChoice{ID: r.ID, Name: r.Name, Members: int(r.Members)}
	}
	return out, nil
}

// MemberExists dice se esiste un membro con quell'identificativo.
func MemberExists(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return membersql.New(tx).MemberExistsByID(ctx, id)
}

// ActiveMemberExists dice se esiste un membro attivo con quell'identificativo.
func ActiveMemberExists(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return membersql.New(tx).ActiveMemberExistsByID(ctx, id)
}
