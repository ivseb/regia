-- name: Mode :one
select mode from separation_settings;

-- name: UpsertMode :exec
insert into separation_settings (tenant_id, mode, updated_by, updated_at)
values (app_tenant(), sqlc.arg(mode), sqlc.narg(updated_by)::uuid, now()) on conflict (tenant_id) do update set mode = excluded.mode,
updated_by = excluded.updated_by, updated_at = now();

-- name: OpenerMaySign :one
select opener_may_sign from separation_settings;

-- name: UpsertOpenerMaySign :exec
insert into separation_settings (tenant_id, opener_may_sign, updated_by, updated_at)
values (app_tenant(), sqlc.arg(allowed)::boolean, sqlc.narg(updated_by)::uuid, now()) on conflict (tenant_id) do update
set opener_may_sign = excluded.opener_may_sign, updated_by = excluded.updated_by, updated_at = now();

-- name: Conflicts :many
with who as (
  select m.id, m.display_name from members m where m.status = 'active' and (
    assignment_held(sqlc.narg(member_id)::uuid, sqlc.narg(group_id)::uuid, sqlc.narg(unit_id)::uuid, m.id)
    or (sqlc.arg(holder_include_sub)::boolean and sqlc.narg(unit_id)::uuid in (select member_unit_tree_ids(m.id))))
)
select distinct w.id::text as member_id, w.display_name, r1.id::text as role_id, r1.name as role_name, r2.id::text as other_role_id, r2.name as other_role_name
from who w
join roles r1 on r1.id = sqlc.arg(role_id)::uuid
join role_assignments ra on assignment_active(ra.valid_from, ra.expires_at)
  and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, w.id)
    or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids(w.id))))
join role_incompatibilities ri on (ri.role_a = r1.id and ri.role_b = ra.role_id) or (ri.role_b = r1.id and ri.role_a = ra.role_id)
join roles r2 on r2.id = ra.role_id
where assignment_scopes_overlap(ra.unit_id, ra.include_sub, ra.element_id, sqlc.narg(scope_unit_id)::uuid, sqlc.arg(include_sub)::boolean, sqlc.narg(scope_element_id)::uuid)
order by 2, 6;

-- name: IncompatibleWith :many
select case when role_a = sqlc.arg(role_id)::uuid then role_b else role_a end::text as other_role
from role_incompatibilities where role_a = sqlc.arg(role_id)::uuid or role_b = sqlc.arg(role_id)::uuid order by 1;

-- name: DeleteIncompatibilities :exec
delete from role_incompatibilities where role_a = sqlc.arg(role_id)::uuid or role_b = sqlc.arg(role_id)::uuid;

-- name: InsertIncompatibilities :exec
insert into role_incompatibilities (tenant_id, role_a, role_b, created_by)
select app_tenant(), least(r.id, sqlc.arg(role_id)::uuid), greatest(r.id, sqlc.arg(role_id)::uuid), sqlc.narg(created_by)::uuid
from roles r where r.id = any(sqlc.arg(others)::uuid[]);
