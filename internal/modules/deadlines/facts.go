package deadlines

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RatificationDenied dice se un organo ha rifiutato di ratificare una decisione presa fuori seduta sull'elemento: è il
// fatto «ratification_denied» che i moduli espongono alle regole di processo e di «Chi approva».
func RatificationDenied(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	var n int
	err := tx.QueryRow(ctx, `select count(*) from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		where rq.element_id::text = $1 and st.ratification_outcome = 'not_ratified'`, elementID).Scan(&n)
	return n > 0, err
}
