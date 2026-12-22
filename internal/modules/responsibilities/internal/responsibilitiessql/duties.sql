-- name: DutyHolders :many
select m.id::text as id, m.display_name,
		  coalesce((select array_agg(distinct p) from (
		    select unnest(r.permissions) p from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		    where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and not (r.permissions && array['*']) and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
		    union all
		    select 'area:' || co.area from config_assignments co
		    where co.kind = '' and assignment_held(co.member_id, co.group_id, co.holder_unit_id, m.id)) x), '{}')::text[] as perms,
		  exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		    where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin'] and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))::boolean as admin
		from members m
		where m.status = 'active' and m.member_type <> 'supplier'
		order by lower(m.display_name);

-- name: OrganizationRoles :many
select id::text as id, coalesce(key, '')::text as key, name, permissions from roles
		where not (permissions && array['*']) and scopes && array['org', 'unit'] order by (key is null), name;

-- name: ProjectManagers :many
select m.id::text as id, m.display_name, count(distinct e.id)::int as projects
		from role_assignments sh
		join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
		join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null and not e.is_draft
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'project'
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		join members m on m.tenant_id = sh.tenant_id and m.status = 'active' and m.member_type <> 'supplier'
		  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, m.id)
		where coalesce(o.category, '') not in ('done', 'cancelled')
		group by m.id, m.display_name
		order by lower(m.display_name);
