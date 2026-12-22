-- name: ClearContacts :exec
delete from role_assignments sh using roles r
where r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = $2
and (sh.element_id = $1 or sh.element_id in (select element_id from ext_progress_claim where work_package_id = $1
  union all select element_id from ext_deliverable where work_package_id = $1));

-- name: MemberStatus :one
select status from members where id = $1;

-- name: AddContact :exec
insert into role_assignments (tenant_id, element_id, role_id, member_id)
select app_tenant(), $1, r.id, $2 from roles r where r.key = $3 on conflict do nothing;

-- name: ContactChildren :many
select element_id::text from ext_progress_claim where work_package_id = $1
union all select element_id::text from ext_deliverable where work_package_id = $1;

-- name: ShareContacts :exec
insert into role_assignments (tenant_id, element_id, role_id, member_id)
select sh.tenant_id, sqlc.arg(child_id), sh.role_id, sh.member_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role)
where sh.element_id = sqlc.arg(wp_id) and sh.member_id is not null on conflict do nothing;

-- name: RoleHolders :many
select sh.member_id, sh.group_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = $2
where sh.element_id = $1;

-- name: Invitee :one
select id::text, status from members where lower(email) = $1 and status <> 'anonymized' limit 1;

-- name: ContactName :one
select display_name from members where id = $1;

-- name: Admins :many
select m.id::text from members m where m.status = 'active' and (sqlc.narg(actor)::uuid is null or m.id <> sqlc.narg(actor)::uuid) and exists (
select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin']
  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id));
