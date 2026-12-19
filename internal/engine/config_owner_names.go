package engine

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// canProcessKey: l'attore configura il processo con questa chiave (booleano, senza errore di accesso).
func canProcessKey(ctx context.Context, tx pgx.Tx, a Actor, key string) (bool, error) {
	return CanConfigure(ctx, tx, a, AreaProcesses, KindProcess, key)
}

// ConfigOwnerNames dà i nomi dei responsabili di un oggetto: quelli dell'oggetto e quelli
// dell'area intera (gruppi o persone). Vuoto se nessuno: allora decide l'amministratore.
func ConfigOwnerNames(ctx context.Context, tx pgx.Tx, area, kind, key string) ([]string, error) {
	rows, err := tx.Query(ctx, `select coalesce(g.name, m.display_name, u.name)
		from config_assignments o
		left join groups g on g.tenant_id = o.tenant_id and g.id = o.group_id
		left join members m on m.tenant_id = o.tenant_id and m.id = o.member_id
		left join org_units u on u.tenant_id = o.tenant_id and u.id = o.holder_unit_id
		where o.area = $1 and ((o.kind = '' and o.key = '') or (o.kind = $2 and o.key = $3))
		order by o.kind = '', lower(coalesce(g.name, m.display_name, u.name))`, area, kind, key)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if area == AreaReviews {
		imp, err := implicitLeads(ctx, tx, ConfigOwnerFilter{Area: area, Kind: kind, Key: key})
		if err != nil {
			return nil, err
		}
		for _, o := range imp {
			if o.Member != nil && !slices.Contains(names, *o.Member) {
				names = append(names, *o.Member)
			}
		}
	}
	if names == nil {
		names = []string{}
	}
	return names, nil
}
