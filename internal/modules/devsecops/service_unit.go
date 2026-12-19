package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ServiceUnit dà l'unità responsabile dell'applicazione di un servizio: nil se il servizio non c'è o non è
// associato a un'applicazione con un'unità.
func ServiceUnit(ctx context.Context, tx pgx.Tx, serviceID string) (*string, error) {
	var unit *string
	err := tx.QueryRow(ctx, `select e.unit_id::text from services sv join elements e on e.tenant_id = sv.tenant_id
		and e.id = sv.application_element_id where sv.id = $1`, serviceID).Scan(&unit)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return unit, err
}
