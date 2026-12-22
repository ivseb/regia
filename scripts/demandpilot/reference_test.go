package pilot_test

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/pilot/contract"
)

// I riferimenti usano direttamente pgx per verificare in modo indipendente il
// trattamento dei filtri facoltativi e dei permessi delle varianti tipizzate.
func originalSearch(ctx context.Context, tx pgx.Tx, q string, limit int, ids []string) ([]contract.Unit, error) {
	if ids == nil {
		ids = []string{} // NULL escluderebbe ogni riga
	}
	rows, err := tx.Query(ctx, `select id, name, kind, code, parent_id from org_units
		where not archived and kind <> 'team' and ($1 = '' or name ilike '%' || $1 || '%' or code ilike '%' || $1 || '%')
		  and (cardinality($2::text[]) = 0 or id::text = any($2))
		order by name, id limit nullif($3, 0)`, q, ids, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[contract.Unit])
}

func originalVisible(ctx context.Context, tx pgx.Tx, ref string) (bool, error) {
	var found bool
	err := tx.QueryRow(ctx, `select exists (select 1 from elements e
				where e.ref in ($1, upper($1)) and e.deleted_at is null and not e.is_draft
				  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))`, ref).Scan(&found)
	return found, err
}
