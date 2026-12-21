package doctor

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

// La connessione del proprietario non rappresenta i privilegi usati dalle richieste.
func ApplicationAccess(ctx context.Context, r *Report, app *pgxpool.Pool) {
	if err := db.CheckApplicationAccess(ctx, app); err != nil {
		r.add("postgres", Fail, "%s", err)
		return
	}
	r.add("postgres", OK, "%s", i18n.T("it", "database.access.valid"))
}
