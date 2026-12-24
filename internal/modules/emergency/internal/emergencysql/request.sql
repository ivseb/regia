-- name: RoleInfo :one
select name, permissions, scopes, emergency from roles where id = $1;

-- name: UnitTarget :one
select id::text as id, name from org_units where id = $1 and not archived;

-- name: CurrentViewer :one
select coalesce(current_setting('app.viewer', true), '')::text;

-- name: SetViewer :exec
select set_config('app.viewer', sqlc.arg(viewer)::text, true);

-- name: ElementTarget :one
select e.id::text as id, e.unit_id, (e.ref || ' ' || e.title)::text as label from elements e
where e.deleted_at is null and e.confidential_root_id is null and (e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text)));

-- name: AccessBusy :one
select exists (select 1 from emergency_accesses x
    left join role_assignments ra on ra.tenant_id = x.tenant_id and ra.id = x.assignment_id
    where x.member_id = sqlc.arg(member_id)::uuid and x.ends_at > now() and ra.revoked_at is null
    and x.unit_id is not distinct from sqlc.narg(unit_id)::uuid and x.element_id is not distinct from sqlc.narg(element_id)::uuid);

-- name: RevokeExpiredEmergencyAssignments :exec
update role_assignments set revoked_at = expires_at where origin = 'emergency' and member_id = $1
and revoked_at is null and expires_at <= now() and element_id is not null;

-- name: InsertEmergencyAssignment :one
insert into role_assignments (tenant_id, role_id, member_id, unit_id, element_id, include_sub, valid_from,
    expires_at, origin, reason, granted_by)
values (app_tenant(), sqlc.arg(role_id), sqlc.arg(member_id), sqlc.narg(unit_id), sqlc.narg(element_id), true, now(),
    now() + make_interval(hours => sqlc.arg(hours)::int), 'emergency', left(sqlc.arg(reason)::text, 500), sqlc.arg(member_id))
returning id::text as id, expires_at;

-- name: InsertEmergencyAccess :one
insert into emergency_accesses (tenant_id, member_id, role_id, assignment_id, unit_id, element_id, owner_unit_id,
    target_label, reason, ends_at) values (app_tenant(), $1, $2, $3, sqlc.narg(unit_id), sqlc.narg(element_id), sqlc.narg(owner_unit_id), $4, $5, $6)
returning id::text as id;

-- name: MemberName :one
select display_name from members where id = $1;
