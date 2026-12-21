package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// TryTenantJob riserva fino al commit il giro che legge i destinatari, scrive
// gli avvisi e segna l'invio in più istruzioni. Se un'altra replica sta già
// lavorando, non trattiene una connessione in attesa. Un rollback rende le
// scadenze di nuovo disponibili al giro successivo.
func TryTenantJob(ctx context.Context, tx pgx.Tx, name string) (bool, error) {
	var taken bool
	err := tx.QueryRow(ctx, `select pg_try_advisory_xact_lock(
   hashtextextended('regia-job:' || app_tenant()::text || ':' || $1::text, 0))`, name).Scan(&taken)
	return taken, err
}
