package admin

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// SimulableRow è una persona che si può simulare, con i dati strutturati ancora in JSON.
type SimulableRow struct {
	MemberID, DisplayName, Email, MemberType         string
	LastLoginAt                                      *time.Time
	Roles, ObjectRoles, Groups, Teams, Bodies, Units []byte
	Supplier                                         string
}

// Elenco delle persone simulabili: attive, con un accesso, escluso chi sta simulando; per ognuna da dove
// le arrivano i permessi (ruoli, ruoli sugli oggetti, gruppi, team, organi, unità) e il fornitore.
const simulablePeopleSQL = `
	select m.id::text, m.display_name, coalesce(nullif(m.email, ''), a.email, ''), m.member_type, a.last_login_at,
	  coalesce((select jsonb_agg(jsonb_build_object('name', r.name, 'key', coalesce(r.key, ''), 'via_group', coalesce(g.name, ''),
	                     'admin', r.permissions && array['*', 'tenant.admin']) order by r.name, g.name)
	            from role_assignments ra
	            join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
	            left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
	            where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
	                  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)), '[]'),
	  coalesce((select jsonb_agg(jsonb_build_object('key', q.key, 'name', q.name, 'elements', q.n) order by q.name)
	            from (select sr.key, sr.name, count(distinct sh.element_id) n
	                  from role_assignments sh
	                  join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id
	                  join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null
	                  where assignment_active(sh.valid_from, sh.expires_at)
	                    and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, m.id)
	                  group by sr.key, sr.name) q), '[]'),
	  coalesce((select jsonb_agg(g.name order by lower(g.name))
	            from group_members gm join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
	            where gm.member_id = m.id and g.system_kind is null), '[]'),
	  coalesce((select jsonb_agg(t.name order by lower(t.name))
	            from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team' where tm.member_id = m.id), '[]'),
	  coalesce((select jsonb_agg(jsonb_build_object('id', b.id, 'name', b.name,
	                     'role', case when b.chair_id = m.id then 'chair' when b.secretary_id = m.id then 'secretary' else 'member' end)
	                     order by case when b.chair_id = m.id then 0 when b.secretary_id = m.id then 1 else 2 end, b.name)
	            from governance_bodies b
	            where not b.archived and (b.chair_id = m.id or b.secretary_id = m.id
	               or exists (select 1 from governance_body_members bm where bm.tenant_id = b.tenant_id and bm.body_id = b.id and bm.member_id = m.id)
	               or exists (select 1 from governance_body_groups bg where bg.tenant_id = b.tenant_id and bg.body_id = b.id
	                          and bg.group_id in (select member_groups(m.id))))), '[]'),
	  coalesce((select jsonb_agg(jsonb_build_object('name', q.name, 'role', q.role) order by lower(q.name))
	            from (select u.name, case when u.manager_id = m.id then 'manager' when bool_or(om.finance_ref) then 'finance_ref' else 'member' end as role
	                  from org_units u
	                  left join unit_members om on om.tenant_id = u.tenant_id and om.unit_id = u.id and om.member_id = m.id
	                  where not u.archived and u.kind not in ('team', 'supplier') and (u.manager_id = m.id or om.member_id is not null)
	                  group by u.id, u.name, u.manager_id) q), '[]'),
	  coalesce((select sp.name from unit_members sm join org_units sp on sp.tenant_id = sm.tenant_id and sp.id = sm.unit_id
	            where sp.kind = 'supplier' and sm.member_id = m.id), '')
	from members m join accounts a on a.id = m.account_id
	where m.status = 'active' and (m.access_until is null or m.access_until > now()) and m.id <> $1
	order by lower(m.display_name) limit 1000`

// SimulablePeople elenca le persone che si possono simulare, escluso il membro reale indicato.
func SimulablePeople(ctx context.Context, tx pgx.Tx, realMember string) ([]SimulableRow, error) {
	rows, err := tx.Query(ctx, simulablePeopleSQL, realMember)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SimulableRow
	for rows.Next() {
		var it SimulableRow
		if err := rows.Scan(&it.MemberID, &it.DisplayName, &it.Email, &it.MemberType, &it.LastLoginAt,
			&it.Roles, &it.ObjectRoles, &it.Groups, &it.Teams, &it.Bodies, &it.Units, &it.Supplier); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
