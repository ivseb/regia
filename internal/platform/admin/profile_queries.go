package admin

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// GroupRef è un gruppo con il suo nome.
type GroupRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MemberRoleKeys dà le chiavi dei ruoli del membro (assegnati o da gruppo), dei ruoli che ha sugli
// oggetti visibili e i nomi dei team di cui fa parte.
func MemberRoleKeys(ctx context.Context, tx pgx.Tx, memberID string) (roles, objectRoles, teams []string, err error) {
	err = tx.QueryRow(ctx, `
			select
			  coalesce((select array_agg(distinct ro.key order by ro.key)
			            from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
			            where ro.key is not null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
			              and assignment_active(ra.valid_from, ra.expires_at)
			              and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1)), '{}'),
			  coalesce((select array_agg(distinct sr.key order by sr.key)
			            from role_assignments sh
			            join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id
			            join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			            where assignment_active(sh.valid_from, sh.expires_at)
			              and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $1)), '{}'),
			  coalesce((select array_agg(distinct t.name order by t.name)
			            from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
			            where tm.member_id = $1), '{}')`, memberID).
		Scan(&roles, &objectRoles, &teams)
	return roles, objectRoles, teams, err
}

// SearchGroups elenca i gruppi il cui nome contiene il testo (già reso sicuro per ilike) o con gli id indicati.
func SearchGroups(ctx context.Context, tx pgx.Tx, like string, ids []string, limit int) ([]GroupRef, error) {
	rows, err := tx.Query(ctx, `select id::text, name from groups
			where ($1 = '' or name ilike '%' || $1 || '%') and (cardinality($2::text[]) = 0 or id::text = any($2))
			order by lower(name), id limit nullif($3, 0)`, like, ids, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GroupRef])
}

// GrantorNames dà i nomi (al massimo 3) di chi amministra l'organizzazione, escluso il membro che chiede.
func GrantorNames(ctx context.Context, tx pgx.Tx, me string) ([]string, error) {
	rows, err := tx.Query(ctx, `
			select m.display_name from members m
			where m.status = 'active' and m.member_type = 'standard' and m.id is distinct from nullif($1, '')::uuid and exists (
			  select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
			  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
			    and assignment_active(ra.valid_from, ra.expires_at)
			    and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
			order by m.display_name limit 3`, me)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if names == nil {
		names = []string{}
	}
	return names, err
}
