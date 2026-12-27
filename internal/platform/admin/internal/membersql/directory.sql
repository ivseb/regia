-- name: DirectGroupChoices :many
select g.id, g.name, (select count(*) from group_members gm where gm.group_id = g.id)::int as members
from groups g where g.system_kind is null order by g.name;

-- name: EffectiveGroupChoices :many
select g.id, g.name, (select count(*) from group_effective_members(g.id))::int as members
from groups g where g.system_kind is null order by lower(g.name);

-- name: MemberExistsByID :one
select exists (select 1 from members where id::text = sqlc.arg(id)::text);

-- name: ActiveMemberExistsByID :one
select exists (select 1 from members where id::text = sqlc.arg(id)::text and status = 'active');

-- name: MemberChoices :many
select id, display_name, member_type, case when sqlc.arg(show_email)::bool then coalesce(email, '') else '' end::text as email,
	(exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id where ra.member_id = members.id and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.key = 'pipeline')
	  and not exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id where ra.member_id = members.id and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.key is distinct from 'pipeline'))::bool as service
from members
where status = 'active' and (sqlc.arg(pattern)::text = '' or display_name ilike '%' || sqlc.arg(pattern)::text || '%')
  and (cardinality(sqlc.arg(ids)::text[]) = 0 or id::text = any(sqlc.arg(ids)::text[]))
  and (not sqlc.arg(only_related)::bool or id = sqlc.arg(viewer)::uuid or exists (
    select 1 from elements e
    where e.tenant_id = members.tenant_id and e.deleted_at is null
      and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
      and (e.reporter_id = sqlc.arg(viewer)::uuid or element_assigned(e.id, sqlc.arg(viewer)::uuid))
      and (e.reporter_id = members.id or e.assignee_id = members.id
           or exists (select 1 from role_assignments sh where sh.element_id = e.id and sh.member_id = members.id)
           or exists (select 1 from comments c where c.element_id = e.id and c.author_id = members.id))))
order by display_name, id limit nullif(sqlc.arg(max_rows)::bigint, 0);

-- name: MemberRoleKeys :one
select
  coalesce((select array_agg(distinct ro.key order by ro.key)
            from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
            where ro.key is not null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
              and assignment_active(ra.valid_from, ra.expires_at)
              and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)::uuid)), '{}')::text[] as roles,
  coalesce((select array_agg(distinct sr.key order by sr.key)
            from role_assignments sh
            join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id
            join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
            where assignment_active(sh.valid_from, sh.expires_at)
              and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid)), '{}')::text[] as object_roles,
  coalesce((select array_agg(distinct t.name order by t.name)
            from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
            where tm.member_id = sqlc.arg(member_id)::uuid), '{}')::text[] as teams;

-- name: MenuRoles :many
-- I ruoli che dicono di che cosa si occupa la persona: sull'organizzazione, sulle unità (anche per appartenenza o perché
-- le guida) e sugli oggetti che può vedere. Quelli di configurazione non contano: hanno la loro voce.
select coalesce(r.key, '')::text as key, r.permissions, r.menu_areas, x.object::boolean as object
from (
  select ra.role_id, ra.element_id is not null as object from role_assignments ra
  left join elements e on e.tenant_id = ra.tenant_id and e.id = ra.element_id
  where ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and assignment_active(ra.valid_from, ra.expires_at)
    and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)::uuid)
    and (ra.element_id is null or (e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))))
  union
  select s.role_id, false from unit_grant_sources(sqlc.arg(member_id)::uuid) s
) x join roles r on r.id = x.role_id;

-- name: WorksInTeam :one
-- Fa parte di un team o guida un'unità che ne ha.
select (exists (select 1 from unit_members m join org_units t on t.tenant_id = m.tenant_id and t.id = m.unit_id and t.kind = 'team' and not t.archived
    where m.member_id = sqlc.arg(member_id)::uuid and (m.valid_to is null or m.valid_to >= current_date))
  or exists (with recursive led as (
      select id from org_units where manager_id = sqlc.arg(member_id)::uuid and not archived
      union select u.id from org_units u join led on u.parent_id = led.id where not u.archived)
    select 1 from org_units t join led on led.id = t.id where t.kind = 'team'))::boolean as works;

-- name: SearchGroups :many
select id::text as id, name from groups
where (sqlc.arg(pattern)::text = '' or name ilike '%' || sqlc.arg(pattern)::text || '%') and (cardinality(sqlc.arg(ids)::text[]) = 0 or id::text = any(sqlc.arg(ids)::text[]))
order by lower(name), id limit nullif(sqlc.arg(max_rows)::bigint, 0);

-- name: GrantorNames :many
select m.display_name from members m
where m.status = 'active' and m.member_type = 'standard' and m.id is distinct from nullif(sqlc.arg(me)::text, '')::uuid and exists (
  select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
    and assignment_active(ra.valid_from, ra.expires_at)
    and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
order by m.display_name limit 3;

-- name: ObjectAccessMembers :many
select id, display_name, member_type, coalesce(account_id::text, '')::text as account,
	(status = 'active' and account_id is not null and (access_until is null or access_until > now()))::bool as active
from members where (sqlc.arg(member)::text = '' or id = nullif(sqlc.arg(member)::text, '')::uuid)
  and (sqlc.arg(filter)::text = '' or strpos(lower(display_name), lower(sqlc.arg(filter)::text)) > 0 or strpos(lower(email), lower(sqlc.arg(filter)::text)) > 0)
order by lower(display_name), id offset sqlc.arg(row_offset)::bigint limit sqlc.arg(row_limit)::bigint;

-- name: ActAsMember :exec
select set_config('app.viewer', sqlc.arg(member_id)::text, true), set_config('app.member_id', sqlc.arg(member_id)::text, true);

-- name: ObjectAccessSources :many
with mg as (select member_groups(sqlc.arg(member_id)::uuid) as id), sources as (
  select r.name as role, g.name as grp
    from role_assignments ra join roles r on r.id = ra.role_id
    left join groups g on g.id = ra.group_id
    where (ra.space_id = sqlc.arg(space_id)::uuid or ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and not sqlc.arg(restricted)::bool)
    and (ra.member_id = sqlc.arg(member_id)::uuid or ra.group_id in (select id from mg))
    and r.permissions && array['*', 'element.read', 'element.write', sqlc.arg(read_permission)::text]
  union
  select sr.name, g.name from role_assignments sh join roles sr on sr.id = sh.role_id
    left join groups g on g.id = sh.group_id
    where sh.element_id = sqlc.arg(element_id)::uuid and (sh.member_id = sqlc.arg(member_id)::uuid or sh.group_id in (select id from mg))
  union
  select g.name, null from element_visibility v join groups g on g.id = v.group_id
    join elements e on e.confidential_root_id = v.element_id
    where e.id = sqlc.arg(element_id)::uuid and v.group_id in (select id from mg)
)
select distinct concat_ws(' → ', grp, role)::text as source from sources order by 1;
