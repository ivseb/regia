package responsibilities

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/rbac"
)

// DutyHolder è una persona attiva con i permessi che ha di suo (senza «*»).
type DutyHolder struct {
	ID    string
	Name  string
	Perms []string
	Admin bool
}

// LoadDutyHolders legge le persone attive con i loro permessi propri, già espansi.
func LoadDutyHolders(ctx context.Context, tx pgx.Tx) ([]DutyHolder, error) {
	rules, err := rbac.Governance(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		select m.id::text, m.display_name,
		  coalesce((select array_agg(distinct p) from (
		    select unnest(r.permissions) p from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		    where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and not (r.permissions && array['*']) and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
		    union all
		    select 'area:' || co.area from config_assignments co
		    where co.kind = '' and assignment_held(co.member_id, co.group_id, co.holder_unit_id, m.id)) x), '{}'),
		  exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		    where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin'] and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
		from members m
		where m.status = 'active' and m.member_type <> 'supplier'
		order by lower(m.display_name)`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DutyHolder, error) {
		var h DutyHolder
		var raw []string
		err := r.Scan(&h.ID, &h.Name, &raw, &h.Admin)
		perms := make([]string, 0, len(raw))
		for _, p := range raw {
			if area, ok := strings.CutPrefix(p, "area:"); ok {
				p = rbac.AreaPermission(area)
			}
			if p != "" {
				perms = append(perms, p)
			}
		}
		h.Perms = rules.Permissions(perms)
		return h, err
	})
	return out, err
}

// DutyRole è un ruolo dell'organizzazione che permette un'azione (mai quello con «*»).
type DutyRole struct {
	ID   string `json:"id"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
}

type RoleWithPerms struct {
	DutyRole
	Perms []string
}

func LoadRolesWithPerms(ctx context.Context, tx pgx.Tx) ([]RoleWithPerms, error) {
	rules, err := rbac.Governance(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select id::text, coalesce(key, ''), name, permissions from roles
		where not (permissions && array['*']) and scopes && array['org', 'unit'] order by (key is null), name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (RoleWithPerms, error) {
		var x RoleWithPerms
		err := r.Scan(&x.ID, &x.Key, &x.Name, &x.Perms)
		x.Perms = rules.Permissions(x.Perms)
		return x, err
	})
}

// ProjectManager è una persona attiva che guida almeno un progetto aperto.
type ProjectManager struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Projects int    `json:"projects"`
}

// ProjectManagers: chi ha il ruolo project_manager su progetti aperti (non chiusi né annullati, non
// bozze), di persona o con un gruppo, con quanti progetti guida. Il ruolo si dà sul progetto, non
// nell'organizzazione: per questo non sta in rbac.Duties.
func ProjectManagers(ctx context.Context, tx pgx.Tx) ([]ProjectManager, error) {
	rows, err := tx.Query(ctx, `
		select m.id::text, m.display_name, count(distinct e.id)
		from role_assignments sh
		join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
		join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null and not e.is_draft
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'project'
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		join members m on m.tenant_id = sh.tenant_id and m.status = 'active' and m.member_type <> 'supplier'
		  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, m.id)
		where coalesce(o.category, '') not in ('done', 'cancelled')
		group by m.id, m.display_name
		order by lower(m.display_name)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ProjectManager, error) {
		var x ProjectManager
		err := r.Scan(&x.ID, &x.Name, &x.Projects)
		return x, err
	})
}
