package requirements

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// CheckNames elenca i controlli DevSecOps tra cui scegliere per la verifica da evidenza: quelli che le pipeline hanno
// mandato, quelli già usati dai requisiti e quelli del catalogo di partenza.
func CheckNames(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select k from (
			select lower(c->>'name') k from (select checks from releases order by released_at desc limit 300) r, jsonb_array_elements(r.checks) c
			union select lower(c->>'name') from (select checks from check_runs order by at desc limit 300) x, jsonb_array_elements(x.checks) c
			union select verification_check from ext_requirement where verification_check is not null
			union select unnest(array['secret_scan', 'sca_block'])) all_checks
		where k is not null and k <> '' order by 1 limit 200`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
