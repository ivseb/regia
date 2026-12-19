package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ConfidentialHiddenFrom dice quali tra i membri indicati non possono vedere almeno uno degli elementi
// (per id o per chiave) che stanno sotto una radice riservata.
func ConfidentialHiddenFrom(ctx context.Context, tx pgx.Tx, ids, refs, members []string) (map[string]bool, error) {
	out := map[string]bool{}
	rows, err := tx.Query(ctx, `with roots as (
				select e.confidential_root_id as id from elements e
				where e.confidential_root_id is not null and (e.id = any($1::uuid[]) or e.id = any (array(select element_ref_id(x) from unnest($2::text[]) x))))
			select m::text from unnest($3::uuid[]) m where exists (select 1 from roots r where not conf_can_see(r.id, m))`, ids, refs, members)
	if err != nil {
		return out, err
	}
	var m string
	_, err = pgx.ForEachRow(rows, []any{&m}, func() error { out[m] = true; return nil })
	return out, err
}

// ElementRefVisible dice se esiste un elemento attivo, non bozza, con quella chiave e visibile a chi guarda.
func ElementRefVisible(ctx context.Context, tx pgx.Tx, ref string) (bool, error) {
	var found bool
	err := tx.QueryRow(ctx, `select exists (select 1 from elements e
				where e.ref in ($1, upper($1)) and e.deleted_at is null and not e.is_draft
				  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))`, ref).Scan(&found)
	return found, err
}
