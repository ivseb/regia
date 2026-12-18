package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// HasAccess dice se il membro ha a che fare con le scoperte (le crea, ne è titolare o partecipante);
// chi amministra ci ha sempre a che fare.
func HasAccess(ctx context.Context, tx pgx.Tx, memberID string, admin bool) (bool, error) {
	var has bool
	err := tx.QueryRow(ctx, `select $2 or exists(select from discovery_config where $1=any(creators)) or exists(select from discoveries where owner_id=$1) or exists(select from discovery_members where member_id=$1)`, memberID, admin).Scan(&has)
	return has, err
}
