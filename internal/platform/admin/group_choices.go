package admin

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// GroupChoice è un gruppo tra cui scegliere (esclusi quelli di sistema), con il numero dei membri.
type GroupChoice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Members int    `json:"members"`
}

// DirectGroupChoices elenca i gruppi con i soli membri diretti, per nome.
func DirectGroupChoices(ctx context.Context, tx pgx.Tx) ([]GroupChoice, error) {
	rows, err := tx.Query(ctx, `select g.id, g.name, (select count(*) from group_members gm where gm.group_id = g.id)::int
		from groups g where g.system_kind is null order by g.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GroupChoice])
}

// EffectiveGroupChoices elenca i gruppi con i membri effettivi (sottogruppi compresi), per nome senza badare alle maiuscole.
func EffectiveGroupChoices(ctx context.Context, tx pgx.Tx) ([]GroupChoice, error) {
	rows, err := tx.Query(ctx, `select g.id, g.name, (select count(*) from group_effective_members(g.id))::int
		from groups g where g.system_kind is null order by lower(g.name)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GroupChoice])
}
