-- name: ActiveStaffIDs :many
select id::text from members where status='active' and member_type in ('standard','requester')
 and account_id is not null and (access_until is null or access_until>now());

-- name: FirstOrgUnit :one
select id::text as id, name from org_units where not archived and (sqlc.arg(unit)::text='' or id::text=sqlc.arg(unit)::text) order by name,id limit 1;

-- name: ActiveMemberLogin :one
select account_id::text as account_id, member_type, tenant_id::text as tenant_id from members where id=sqlc.arg(member_id)::uuid and status='active' and (access_until is null or access_until>now());

-- name: ProcessVersionDefinition :one
select definition from process_versions where id=sqlc.arg(version_id)::uuid;
