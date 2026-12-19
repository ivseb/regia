package approval

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// «Chi approva» avvisa quando un passo chiede un ruolo che le richieste aperte non hanno. Prima si
// poteva scegliere come approvatore un ruolo che sulle richieste nessuno
// assegna: l'errore arrivava solo a chi chiedeva l'approvazione, con una chiave tecnica. Ora
// l'anteprima del salvataggio dice «N richieste aperte non hanno questo ruolo», ruolo per ruolo.

// roleGaps conta, per ogni ruolo citato dalle regole, le richieste aperte del tipo della politica che
// non lo hanno assegnato. Senza tipo (politiche dei moduli: budget, deroghe…) non dice nulla.
func roleGaps(ctx context.Context, tx pgx.Tx, typeID string, p Policy) ([]Change, error) {
	if typeID == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	var roles []string
	for _, r := range p.Rules {
		for _, st := range r.Steps {
			for _, a := range st.Approvers {
				if a.Role != "" && !seen[a.Role] {
					seen[a.Role] = true
					roles = append(roles, a.Role)
				}
			}
		}
	}
	if len(roles) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select r.key, coalesce(nullif(r.name, ''), r.key), count(e.id)
		from unnest($2::text[]) k(key)
		join roles r on r.key = k.key
		left join elements e on e.type_id = $1 and e.deleted_at is null
			and not exists (select 1 from options o where o.tenant_id = e.tenant_id and o.id = e.state_id and o.category in ('done', 'cancelled'))
			and not exists (select 1 from role_assignments sh where sh.tenant_id = e.tenant_id and sh.element_id = e.id and sh.role_id = r.id
				and assignment_active(sh.valid_from, sh.expires_at))
		group by r.key, r.name
		having count(e.id) > 0
		order by r.name`, typeID, roles)
	if err != nil {
		return nil, err
	}
	out := []Change{}
	var key, name string
	var n int
	_, err = pgx.ForEachRow(rows, []any{&key, &name, &n}, func() error {
		out = append(out, Change{"role_missing_open", map[string]any{"role": name, "role_key": key, "count": n}})
		return nil
	})
	return out, err
}
