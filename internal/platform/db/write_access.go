package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type writeCheckKey struct{}

// WithWriteCheck associa la verifica dei diritti alla richiesta. Ogni transazione
// di scrittura la esegue con la propria connessione e il proprio tenant.
func WithWriteCheck(ctx context.Context, verify func(context.Context, pgx.Tx, string) error) context.Context {
	return context.WithValue(ctx, writeCheckKey{}, verify)
}

func verifyWrite(ctx context.Context, tx pgx.Tx, tenantID string) error {
	check, _ := ctx.Value(writeCheckKey{}).(func(context.Context, pgx.Tx, string) error)
	if check != nil {
		return check(ctx, tx, tenantID)
	}
	return nil
}
