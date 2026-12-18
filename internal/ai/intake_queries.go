package ai

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// IntakeRunning dice se la persona ha un'analisi di richiesta ancora in corso (iniziata negli ultimi quindici minuti).
func IntakeRunning(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	var running bool
	err := tx.QueryRow(ctx, `select exists(select 1 from request_ai_intake where created_by=$1 and state='running' and created_at>now()-interval '15 minutes')`, memberID).Scan(&running)
	return running, err
}
