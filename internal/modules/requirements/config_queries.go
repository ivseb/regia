package requirements

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/requirements/internal/reqsql"
)

// CheckNames elenca i controlli DevSecOps tra cui scegliere per la verifica da evidenza: quelli che le pipeline hanno
// mandato, quelli già usati dai requisiti e quelli del catalogo di partenza.
func CheckNames(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return reqsql.New(tx).CheckNames(ctx)
}
