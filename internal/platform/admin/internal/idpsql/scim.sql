-- name: ListSCIMUsers :many
select m.id, coalesce(m.scim_external_id, '') as external_id,
	coalesce(m.scim_user_name, nullif(m.email, ''), a.email, '') as user_name, m.display_name, coalesce(nullif(m.email, ''), a.email, '') as email,
	m.status in ('active', 'invited') as active, coalesce(m.idp_department, '') as department, m.created_at as created, m.updated_at as modified
from members m left join accounts a on a.id = m.account_id
where m.status <> 'anonymized' and m.member_type <> 'service'
  and (sqlc.narg(username)::text is null or lower(coalesce(m.scim_user_name, nullif(m.email, ''), a.email)) = lower(sqlc.narg(username)::text))
  and (sqlc.narg(external_id)::text is null or m.scim_external_id = sqlc.narg(external_id)::text)
  and (sqlc.narg(id)::uuid is null or m.id = sqlc.narg(id)::uuid)
  and (sqlc.narg(email)::text is null or lower(coalesce(nullif(m.email, ''), a.email)) = lower(sqlc.narg(email)::text))
order by m.created_at, m.id offset sqlc.arg(row_offset)::bigint limit sqlc.arg(row_limit)::bigint;

-- name: CountSCIMUsers :one
select count(*) from members m left join accounts a on a.id = m.account_id
where m.status <> 'anonymized' and m.member_type <> 'service'
  and (sqlc.narg(username)::text is null or lower(coalesce(m.scim_user_name, nullif(m.email, ''), a.email)) = lower(sqlc.narg(username)::text))
  and (sqlc.narg(external_id)::text is null or m.scim_external_id = sqlc.narg(external_id)::text)
  and (sqlc.narg(id)::uuid is null or m.id = sqlc.narg(id)::uuid)
  and (sqlc.narg(email)::text is null or lower(coalesce(nullif(m.email, ''), a.email)) = lower(sqlc.narg(email)::text));

-- name: GetSCIMUser :one
select m.id, coalesce(m.scim_external_id, '') as external_id,
	coalesce(m.scim_user_name, nullif(m.email, ''), a.email, '') as user_name, m.display_name, coalesce(nullif(m.email, ''), a.email, '') as email,
	m.status in ('active', 'invited') as active, coalesce(m.idp_department, '') as department, m.created_at as created, m.updated_at as modified
from members m left join accounts a on a.id = m.account_id
where m.status <> 'anonymized' and m.member_type <> 'service' and m.id = sqlc.arg(id);

-- name: SCIMUserTaken :one
select exists (select 1 from members m left join accounts a on a.id = m.account_id
	where m.status <> 'anonymized' and (lower(m.scim_user_name) = lower(sqlc.arg(user_name)::text)
	  or lower(coalesce(nullif(m.email, ''), a.email)) = sqlc.arg(email)::text));

-- name: AccountIDByEmail :one
select id from accounts where lower(email) = sqlc.arg(email)::text;

-- name: InsertAccount :exec
insert into accounts (id, email, display_name) values (sqlc.arg(id), sqlc.arg(email), sqlc.arg(display_name));

-- name: InsertSCIMMember :exec
insert into members (tenant_id, id, account_id, display_name, email, member_type, status, origin,
	scim_external_id, scim_user_name, suspended_source, idp_department)
values (app_tenant(), sqlc.arg(id), sqlc.arg(account_id)::uuid, sqlc.arg(display_name), sqlc.arg(email)::text, 'standard', sqlc.arg(status), 'scim',
	nullif(sqlc.arg(external_id)::text, ''), sqlc.arg(user_name)::text, sqlc.narg(suspended_source), nullif(sqlc.arg(department)::text, ''));

-- name: AddToAllMembersGroup :exec
insert into group_members (tenant_id, group_id, member_id)
select app_tenant(), id, sqlc.arg(member_id)::uuid from groups where system_kind = 'all_members';

-- name: SCIMMemberForUpdate :one
select status, suspended_source, account_id from members
where id = sqlc.arg(id) and status <> 'anonymized' and member_type <> 'service' for update;

-- name: UpdateSCIMMember :exec
update members set display_name = sqlc.arg(display_name), scim_user_name = sqlc.arg(user_name)::text, scim_external_id = nullif(sqlc.arg(external_id)::text, ''),
	email = sqlc.arg(email)::text, idp_department = nullif(sqlc.arg(department)::text, ''), updated_at = now() where id = sqlc.arg(id);

-- name: ReactivateMember :exec
update members set status = 'active', suspended_source = null, updated_at = now() where id = sqlc.arg(id);

-- name: GetSCIMGroup :one
select id, external_id, display_name, created_at, updated_at from idp_groups where id = sqlc.arg(id) and source = 'scim';

-- name: SCIMGroupMembers :many
select m.id as value, m.display_name as display from idp_group_members gm join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
where gm.idp_group_id = sqlc.arg(idp_group_id) and m.status <> 'anonymized' order by m.id;

-- name: CountSCIMGroups :one
select count(*) from idp_groups
where source = 'scim'
  and (sqlc.narg(display_name)::text is null or lower(display_name) = lower(sqlc.narg(display_name)::text))
  and (sqlc.narg(external_id)::text is null or lower(external_id) = lower(sqlc.narg(external_id)::text))
  and (sqlc.narg(id)::uuid is null or id = sqlc.narg(id)::uuid);

-- name: ListSCIMGroupIDs :many
select id from idp_groups
where source = 'scim'
  and (sqlc.narg(display_name)::text is null or lower(display_name) = lower(sqlc.narg(display_name)::text))
  and (sqlc.narg(external_id)::text is null or lower(external_id) = lower(sqlc.narg(external_id)::text))
  and (sqlc.narg(id)::uuid is null or id = sqlc.narg(id)::uuid)
order by created_at, id offset sqlc.arg(row_offset)::bigint limit sqlc.arg(row_limit)::bigint;

-- name: CountKnownMembers :one
select count(*) from members where id = any(sqlc.arg(member_ids)::uuid[]) and status <> 'anonymized';

-- name: DeleteGroupMembersNotIn :one
with del as (delete from idp_group_members where idp_group_id = sqlc.arg(idp_group_id) and not (member_id = any(sqlc.arg(member_ids)::uuid[])) returning member_id)
select coalesce(array_agg(member_id::text), '{}')::text[] from del;

-- name: InsertGroupMembers :one
with ins as (insert into idp_group_members (tenant_id, idp_group_id, member_id)
	select app_tenant(), sqlc.arg(idp_group_id)::uuid, m from unnest(sqlc.arg(member_ids)::uuid[]) m on conflict do nothing returning member_id)
select coalesce(array_agg(member_id::text), '{}')::text[] from ins;

-- name: IdPGroupByExternalID :one
select id, source from idp_groups where lower(external_id) = lower(sqlc.arg(external_id)::text) for update;

-- name: AdoptIdPGroup :exec
update idp_groups set source = 'scim', display_name = sqlc.arg(display_name), updated_at = now() where id = sqlc.arg(id);

-- name: InsertSCIMGroup :exec
insert into idp_groups (tenant_id, id, external_id, display_name, source) values (app_tenant(), sqlc.arg(id), sqlc.arg(external_id), sqlc.arg(display_name), 'scim');

-- name: RenameSCIMGroup :execrows
update idp_groups set display_name = sqlc.arg(display_name), updated_at = now() where id = sqlc.arg(id) and source = 'scim';

-- name: DeleteSCIMGroup :execrows
delete from idp_groups where id = sqlc.arg(id) and source = 'scim';
