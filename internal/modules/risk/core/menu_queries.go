package core

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/risk/internal/incidentsql"
)

// HasOwnRegisterItems dice se il membro ha a che fare con rischi o incidenti: li ha segnalati, creati o
// li segue, oppure è project manager di un progetto a cui sono legati. Serve alla voce di menu per chi non
// legge i registri per intero.
func HasOwnRegisterItems(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	return incidentsql.New(tx).HasOwnRegisterItems(ctx, &memberID)
}
