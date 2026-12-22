package core

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects/internal/suppliersql"
)

// TrancheSetting legge la scelta dell'organizzazione: on = accesa; set = qualcuno l'ha già impostata.
func TrancheSetting(ctx context.Context, tx pgx.Tx) (on, set bool, err error) {
	v, err := suppliersql.New(tx).TrancheSetting(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, false, err
	}
	if v == nil {
		return false, false, nil
	}
	return *v, true, nil
}
