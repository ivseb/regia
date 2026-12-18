package approval

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// StageCurrent è lo stato attuale della politica con quello stage: versione e regole. Senza riga
// (la politica nasce alla prima modifica) la versione è 0.
func StageCurrent(ctx context.Context, tx pgx.Tx, stage string) (any, error) {
	var v int
	var rules json.RawMessage
	err := tx.QueryRow(ctx, `select version, rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1`, stage).Scan(&v, &rules)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]any{"version": 0}, nil
	}
	return map[string]any{"version": v, "rules": rules}, err
}

// PolicyName è il nome della politica con quell'identificativo.
func PolicyName(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var n string
	err := tx.QueryRow(ctx, `select name from approval_policies where id::text = $1`, id).Scan(&n)
	return n, err
}

// PolicyCurrentVersion è la versione corrente della politica con quell'identificativo (UUID).
func PolicyCurrentVersion(ctx context.Context, tx pgx.Tx, id string) (int, error) {
	var v int
	err := tx.QueryRow(ctx, `select version from approval_policies where id = $1::uuid`, id).Scan(&v)
	return v, err
}

// ActiveStagePolicy legge identificativo e regole della politica attiva di uno stage (a parità, quella
// non legata a un tipo viene dopo). Restituisce pgx.ErrNoRows se non c'è.
func ActiveStagePolicy(ctx context.Context, tx pgx.Tx, stage string) (id string, rules json.RawMessage, err error) {
	err = tx.QueryRow(ctx, `select id::text, rules from approval_policies where stage = $1 and active order by type_id nulls last limit 1`, stage).Scan(&id, &rules)
	return id, rules, err
}
