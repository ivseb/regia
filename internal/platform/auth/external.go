package auth

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// externalPermissions sono i permessi d'organizzazione di una persona esterna: solo quelli dei ruoli segnati
// «assegnabile a un esterno sull'organizzazione» (il revisore esterno), tenuti di persona, con una scadenza
// che rispetta il limite del ruolo. Un altro ruolo, anche se qualcuno lo ha dato lo stesso (un import, una regola
// dell'IdP), non conta: è il tetto degli esterni.
func externalPermissions(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		select distinct unnest(r.permissions)
		from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
		  and r.external_org and ra.member_id = $1::uuid
		  and ra.expires_at is not null and assignment_active(ra.valid_from, ra.expires_at)
		  and (r.expiry_max_days is null or ra.expires_at <= ra.valid_from + make_interval(days => r.expiry_max_days + 1))`, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
