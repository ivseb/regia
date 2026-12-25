-- name: MemberIDExists :one
select exists (select 1 from members where id = sqlc.arg(id));

-- name: MemberGroups :many
select g.id, g.name from groups g
where g.id in (select group_id from group_members where member_id = sqlc.arg(member_id)) order by g.name;

-- name: AccessGrants :many
-- Gli incarichi non più validi restano leggibili. Per le unità la sorgente è la stessa del controllo dei permessi
-- (unit_grant_sources): decide lei quali valgono e che cosa danno.
with person as materialized (select sqlc.arg(member_id)::uuid as id, sqlc.arg(member_type)::text as kind),
unit_sources as materialized (
  select s.unit_id, s.include_sub, s.permissions, s.assignment_id, s.source, s.role_id from unit_grant_sources((select id from person)) s
),
substitutes as materialized (
  select d.from_member_id as id, max(d.valid_to) as valid_to
  from delegations d
  where d.to_member_id = (select id from person) and d.scope = 'all' and assignment_active(d.valid_from, d.valid_to)
    and d.from_member_id in (select substituted_members((select id from person)))
  group by d.from_member_id
),
explicit_grants as (
  select r.id as role_id, r.name as role,
    case when ra.unit_id is not null then array(select p from unnest(us.permissions) p where unit_scoped_permission(p))
      else r.permissions end as permissions,
    case when ra.unit_id is not null then 'unit' when ra.space_id is not null then 'space' else 'tenant' end as scope,
    coalesce(ra.unit_id, ra.space_id)::text as scope_id, coalesce(u.name, sp.name, '') as scope_name, coalesce(u.kind, '') as unit_kind,
    coalesce(us.include_sub, ra.unit_id is not null and ra.include_sub) as include_sub,
    case when ra.member_id = (select id from person) then 'direct' when g.id is not null then 'group'
      when hu.id is not null then 'unit' else 'substitute' end as source,
    coalesce(ra.member_id, ra.group_id, ra.holder_unit_id)::text as holder_id,
    coalesce(g.name, hu.name, m.display_name, '') as holder_name,
    ra.id::text as assignment_id, ra.origin as origin,
    case when ra.revoked_at is not null then 'revoked'
      when ra.expires_at <= now() or gm.expires_at <= now() then 'expired'
      when ra.valid_from > now() then 'scheduled'
      when ra.unit_id is not null then case when us.assignment_id is null then 'inactive' else 'active' end
      when ra.space_id is not null then
        case when assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, (select id from person)) then 'active' else 'inactive' end
      when (select kind from person) = 'supplier' then
        case when r.external_org and ra.member_id = (select id from person) and ra.expires_at is not null
          and (r.expiry_max_days is null or ra.expires_at <= ra.valid_from + make_interval(days => r.expiry_max_days + 1))
          then 'active' else 'inactive' end
      when assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, (select id from person))
        or (su.id is not null and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import']) then 'active'
      else 'inactive' end as state,
    ra.valid_from as starts_at, ra.expires_at, coalesce(gm.expires_at, su.valid_to) as holder_expiry
  from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  left join unit_sources us on us.assignment_id = ra.id
  left join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.unit_id
  left join org_units hu on hu.tenant_id = ra.tenant_id and hu.id = ra.holder_unit_id
  left join spaces sp on sp.tenant_id = ra.tenant_id and sp.id = ra.space_id
  left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
  left join group_members gm on gm.tenant_id = ra.tenant_id and gm.group_id = ra.group_id and gm.member_id = (select id from person)
  left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
  left join substitutes su on su.id = ra.member_id and ra.space_id is null and ra.member_id <> (select id from person)
  where ra.element_id is null and ra.discovery_id is null and ra.config_kind is null
    and (ra.member_id = (select id from person) or gm.group_id is not null or su.id is not null or us.assignment_id is not null
      or (ra.unit_id is not null and ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids((select id from person))))
      or ra.holder_unit_id in (select member_unit_ids((select id from person))))
), implicit_grants (role_id, role, permissions, scope, scope_id, scope_name, unit_kind, include_sub, source, holder_id, holder_name, assignment_id, origin, state, starts_at, expires_at, holder_expiry) as (
  select r.id, r.name, array(select p from unnest(us.permissions) p where unit_scoped_permission(p)),
    'unit', u.id::text, u.name, u.kind, us.include_sub, us.source, u.id::text, u.name, '', 'system', 'active',
    null::timestamptz, null::timestamptz, (um.valid_to + time '23:59:59') at time zone current_setting('TimeZone')
  from unit_sources us
  join org_units u on u.id = us.unit_id
  join roles r on r.tenant_id = u.tenant_id and r.id = us.role_id
  left join unit_members um on um.tenant_id = u.tenant_id and um.unit_id = u.id and um.member_id = (select id from person) and us.source = 'membership'
  where us.assignment_id is null
  union all
  select r.id, r.name, '{}'::text[], 'unit', u.id::text, u.name, u.kind, u.kind <> 'company', 'membership', u.id::text, u.name, '', 'system',
    case when um.valid_to < current_date then 'expired' else 'inactive' end,
    null::timestamptz, null::timestamptz, (um.valid_to + time '23:59:59') at time zone current_setting('TimeZone')
  from unit_members um
  join org_units u on u.tenant_id = um.tenant_id and u.id = um.unit_id
  join roles r on r.tenant_id = u.tenant_id and r.id = u.member_role_id
  where um.member_id = (select id from person)
    and not exists (select 1 from unit_sources us where us.source = 'membership' and us.unit_id = u.id)
)
select distinct x.role_id::text as role_id, x.role::text as role, x.permissions::text[] as permissions, x.scope::text as scope,
  x.scope_id::text as scope_id, x.scope_name::text as scope_name, x.unit_kind::text as unit_kind, x.include_sub::boolean as include_sub,
  x.source::text as source, x.holder_id::text as holder_id, x.holder_name::text as holder_name, x.assignment_id::text as assignment_id,
  x.origin::text as origin, x.state::text as state, x.starts_at, x.expires_at, x.holder_expiry,
  to_char(x.expires_at - interval '1 second', 'YYYY-MM-DD') as last_day, to_char(x.holder_expiry - interval '1 second', 'YYYY-MM-DD') as holder_last_day
from (select e.role_id, e.role, e.permissions, e.scope, e.scope_id, e.scope_name, e.unit_kind, e.include_sub, e.source, e.holder_id, e.holder_name, e.assignment_id, e.origin, e.state, e.starts_at, e.expires_at, e.holder_expiry from explicit_grants e union all select i.role_id, i.role, i.permissions, i.scope, i.scope_id, i.scope_name, i.unit_kind, i.include_sub, i.source, i.holder_id, i.holder_name, i.assignment_id, i.origin, i.state, i.starts_at, i.expires_at, i.holder_expiry from implicit_grants i) x
order by scope, scope_name, role, source, holder_id, assignment_id;

-- name: MemberAccess :one
select member_type, (status = 'active' and (access_until is null or access_until > now()))::boolean as enabled
from members where id = sqlc.arg(id);

-- name: InviteRoles :many
select id, permissions, ('org' = any(scopes))::boolean as org_scope, expiry_max_days from roles where id = any(sqlc.arg(role_ids)::uuid[]);

-- name: GroupPermissions :one
select coalesce(array_agg(distinct p), '{}')::text[] from (
		select unnest(r.permissions) p from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ra.group_id = any(sqlc.arg(group_ids)::uuid[])) x;

-- name: AssignmentToRevoke :one
select ra.role_id, ra.member_id, ra.group_id, r.permissions from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id where ra.id = sqlc.arg(id) and ra.element_id is null and ra.discovery_id is null and ra.config_kind is null for update of ra;

-- name: DeleteRoleAssignment :exec
delete from role_assignments where id = sqlc.arg(id);

-- name: GroupIsSystem :one
select (system_kind is not null)::bool as system from groups where id = sqlc.arg(id);

-- name: DeleteGroupMember :execrows
delete from group_members where group_id = sqlc.arg(group_id) and member_id = sqlc.arg(member_id);

-- name: GroupIdPManaged :one
select exists (select 1 from idp_group_mappings where group_id = sqlc.arg(group_id)::uuid);

-- name: AnyGroupIdPManaged :one
select exists (select 1 from idp_group_mappings where group_id = any(sqlc.arg(group_ids)::uuid[]));

-- name: AnyGroupUnitManaged :one
select exists (select 1 from groups where id = any(sqlc.arg(group_ids)::uuid[]) and source_unit_id is not null);

-- name: RoleAssignmentExists :one
select exists (select 1 from role_assignments where role_id = sqlc.arg(role_id) and space_id is null and element_id is null and unit_id is null and discovery_id is null and config_kind is null
	and member_id is not distinct from sqlc.narg(member_id)::uuid and group_id is not distinct from sqlc.narg(group_id)::uuid);

-- name: InsertRoleAssignment :exec
insert into role_assignments (tenant_id, id, role_id, member_id, group_id, expires_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(role_id), sqlc.narg(member_id), sqlc.narg(group_id), sqlc.narg(expires_at));

-- name: RoleForAssignment :one
select permissions, external_org, expiry_max_days, ('org' = any(scopes))::boolean as org_scope from roles where id = sqlc.arg(id);

-- name: MemberKind :one
select status, member_type from members where id = sqlc.arg(id);
