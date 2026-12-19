package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// HasAccess dice se il membro ha a che fare con le scoperte (le crea, ne è titolare o ha un incarico su una di esse);
// chi amministra ci ha sempre a che fare.
func HasAccess(ctx context.Context, tx pgx.Tx, memberID string, admin bool) (bool, error) {
	var has bool
	err := tx.QueryRow(ctx, `select $2 or exists(select from discovery_config where $1=any(creators)) or exists(select from discoveries where owner_id=$1) or exists(select from role_assignments ra join roles r on r.id=ra.role_id and 'discovery'=any(r.scopes)
 where ra.discovery_id is not null and ra.revoked_at is null and assignment_active(ra.valid_from,ra.expires_at)
 and assignment_held(ra.member_id,ra.group_id,ra.holder_unit_id,$1))`, memberID, admin).Scan(&has)
	return has, err
}
