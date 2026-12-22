package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/deploysql"
)

// ServiceUnit dà l'unità responsabile dell'applicazione di un servizio: nil se il servizio non c'è o non è
// associato a un'applicazione con un'unità.
func ServiceUnit(ctx context.Context, tx pgx.Tx, serviceID string) (*string, error) {
	unit, err := deploysql.New(tx).ServiceApplicationUnit(ctx, serviceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return unit, err
}
