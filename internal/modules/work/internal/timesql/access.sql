-- name: UnitsOnSpace :one
select exists (select from org_units where kind = 'team' and space_id = sqlc.arg(space_id)::uuid and not archived
	and id = any(sqlc.arg(units)::uuid[]));

-- name: LeadsSpace :one
select coalesce(exists (select 1 from spaces where id = sqlc.arg(space_id)::uuid and lead_id = sqlc.narg(member_id)::uuid)
	or exists (select 1 from org_units where kind = 'team' and space_id = sqlc.arg(space_id)::uuid and manager_id = sqlc.narg(member_id)::uuid and not archived), false)::bool;

-- name: InSpaceTeam :one
select coalesce(exists (select 1 from spaces where id = sqlc.arg(space_id)::uuid and lead_id = sqlc.arg(member_id)::uuid)
	or exists (select 1 from org_units t where t.kind = 'team' and t.space_id = sqlc.arg(space_id)::uuid
	           and (t.manager_id = sqlc.arg(member_id)::uuid or exists (select 1 from unit_members tm where tm.unit_id = t.id and tm.member_id = sqlc.arg(member_id)::uuid))), false)::bool;

-- name: Granters :many
select m.display_name from members m
where m.status = 'active' and m.member_type = 'standard' and m.id is distinct from sqlc.narg(actor)::uuid and exists (
  select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
    and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
order by m.display_name limit 3;

-- name: SpaceByKey :one
select s.id, s.key, s.name, t.id as team_id, t.name as team from spaces s
left join org_units t on t.tenant_id = s.tenant_id and t.space_id = s.id
where s.key = $1 and not s.archived and program_space_access(s.id,conf_viewer()) limit 1;

-- name: DeliveryAccess :one
select count(*) > 0 as scoped, coalesce(bool_or(t.manager_id = sqlc.arg(member_id)::uuid or
 (program_team_access(t.id, sqlc.arg(member_id)::uuid) and sqlc.arg(can_write)::bool) or exists(select from program_duties(sqlc.arg(member_id)::uuid) d where d.duty = 'delivery' and d.program_id = x.program_id)), false)::bool as allowed
from org_units t join program_applications x on t.id = x.team_id where t.space_id = sqlc.arg(space_id)::uuid;
