package ai

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
)

// IntakeRunning dice se la persona ha un'analisi di richiesta ancora in corso (iniziata negli ultimi quindici minuti).
func IntakeRunning(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	return aisql.New(tx).IntakeRunning(ctx, memberID)
}
