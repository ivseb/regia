-- name: Enabled :one
select enabled from tenant_emergency;

-- name: SetEnabled :exec
insert into tenant_emergency (tenant_id, enabled, updated_at, updated_by) values (app_tenant(), sqlc.arg(enabled), now(), sqlc.narg(updated_by))
on conflict (tenant_id) do update set enabled = excluded.enabled, updated_at = now(), updated_by = excluded.updated_by;

-- name: RoleForUpdate :one
select permissions, scopes from roles where id = $1 for update;

-- name: SetRoleEmergency :exec
update roles set emergency = $2 where id = $1;

-- name: HeldEmergencyRoles :many
select r.id::text as id, r.name, r.scopes from roles r
where r.emergency and exists (select 1 from role_assignments ra where ra.role_id = r.id and ra.revoked_at is null
    and ra.origin <> 'emergency' and assignment_active(ra.valid_from, ra.expires_at)
    and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)::uuid))
order by lower(r.name);
