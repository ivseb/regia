package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// FieldKeyName è un oggetto di configurazione con la sua chiave e il nome leggibile.
type FieldKeyName struct {
	Key, Name string
}

// CustomFieldNames elenca i campi che non sono di sistema, per nome.
func CustomFieldNames(ctx context.Context, tx pgx.Tx) ([]FieldKeyName, error) {
	rows, err := tx.Query(ctx, `select key, name from field_defs where not is_system order by lower(name)`)
	if err != nil {
		return nil, err
	}
	var out []FieldKeyName
	for rows.Next() {
		var f FieldKeyName
		if err := rows.Scan(&f.Key, &f.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, f)
	}
	rows.Close()
	return out, rows.Err()
}

// ConfigOwnerLabels dà i nomi dei responsabili di un oggetto o di tutta l'area (incarichi di gestore), senza voci vuote.
func ConfigOwnerLabels(ctx context.Context, tx pgx.Tx, area, kind, key string) ([]string, error) {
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
	names = slices.DeleteFunc(names, func(n string) bool { return strings.TrimSpace(n) == "" })
	if names == nil {
		names = []string{}
	}
	return names, nil
}
