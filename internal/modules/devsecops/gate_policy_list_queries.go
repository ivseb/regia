package devsecops

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// GateEnvironment è un ambiente con la sua politica di rilascio.
type GateEnvironment struct {
	ID, Environment string
}

// GateEnvironments elenca gli ambienti che hanno una politica di rilascio, per nome.
func GateEnvironments(ctx context.Context, tx pgx.Tx) ([]GateEnvironment, error) {
	rows, err := tx.Query(ctx, `select id::text, environment from gate_policies order by environment`)
	if err != nil {
		return nil, err
	}
	var out []GateEnvironment
	for rows.Next() {
		var g GateEnvironment
		if err := rows.Scan(&g.ID, &g.Environment); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, g)
	}
	rows.Close()
	return out, rows.Err()
}
