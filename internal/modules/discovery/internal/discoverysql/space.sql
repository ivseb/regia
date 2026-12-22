-- name: SetOverrideSession :exec
select set_config('regia.discovery_override', sqlc.arg(session)::text, true);

-- name: LoadHead :one
select d.id::text as id, d.title, d.goal, (case
 when exists(select from discovery_overrides o where o.discovery_id=d.id and o.member_id=app_member() and o.session_hash=current_setting('regia.discovery_override',true) and o.expires>now()) then 'admin'
 when d.owner_id=app_member() then 'owner'
 else discovery_access_of(d.id, app_member()) end)::text as access, d.rev, d.archived, d.changed,
 (coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev)::boolean as unread
from discoveries d where d.id=sqlc.arg(id)::uuid and discovery_visible(d.id);

-- name: LoadHeadForUpdate :one
select d.id::text as id, d.title, d.goal, (case
 when exists(select from discovery_overrides o where o.discovery_id=d.id and o.member_id=app_member() and o.session_hash=current_setting('regia.discovery_override',true) and o.expires>now()) then 'admin'
 when d.owner_id=app_member() then 'owner'
 else discovery_access_of(d.id, app_member()) end)::text as access, d.rev, d.archived, d.changed,
 (coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev)::boolean as unread
from discoveries d where d.id=sqlc.arg(id)::uuid and discovery_visible(d.id) for update;

-- name: CreatorsAndRepositories :one
select exists(select from discovery_config where app_member()=any(creators)) as can_create,
 coalesce((select repositories from discovery_config),'{}')::text[] as repositories;

-- name: ListHeads :many
select d.id::text as id, d.title, left(d.goal,200)::text as goal, (case
 when exists(select from discovery_overrides o where o.discovery_id=d.id and o.member_id=app_member() and o.session_hash=current_setting('regia.discovery_override',true) and o.expires>now()) then 'admin'
 when d.owner_id=app_member() then 'owner'
 else discovery_access_of(d.id, app_member()) end)::text as access, d.rev, d.archived, d.changed,
 (coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev)::boolean as unread
from discoveries d where discovery_visible(d.id) and position(lower(sqlc.arg(query)::text) in lower(d.title))>0
order by d.archived,d.changed desc,d.id limit 51 offset sqlc.arg(row_offset)::bigint;

-- name: ListCreators :many
select id::text as id, display_name as name, 'creator'::text as access from members
where id=any((select creators from discovery_config)::uuid[]) order by display_name;

-- name: IsActiveStandardMember :one
select exists(select from members where id=sqlc.arg(id)::uuid and status='active' and member_type='standard');

-- name: CurrentMemberStillActive :one
select exists(select from members where id=app_member() and member_type='standard' and status='active' and (access_until is null or access_until>now()));

-- name: CreateSpace :one
insert into discoveries(owner_id,title,goal) select app_member(),sqlc.arg(title),sqlc.arg(goal) where sqlc.arg(admin)::boolean or exists(select from discovery_config where app_member()=any(creators)) returning id::text;

-- name: EnsureConfig :exec
insert into discovery_config default values on conflict do nothing;

-- name: SetRepositories :exec
update discovery_config set repositories=$1;

-- name: SetCreator :exec
update discovery_config set creators=case when sqlc.arg(granted)::boolean then array_append(array_remove(creators,sqlc.arg(member)::uuid),sqlc.arg(member)::uuid) else array_remove(creators,sqlc.arg(member)::uuid) end;

-- name: UpsertOverride :exec
insert into discovery_overrides(discovery_id,member_id,session_hash,reason,expires)
 select id,app_member(),sqlc.arg(session),sqlc.arg(reason),now()+interval '15 min' from discoveries where id=sqlc.arg(id)::uuid
 on conflict(tenant_id,discovery_id,member_id,session_hash) do update set reason=excluded.reason,expires=excluded.expires;

-- name: EndOverride :exec
delete from discovery_overrides where discovery_id=sqlc.arg(id)::uuid and member_id=app_member() and session_hash=sqlc.arg(session);

-- name: HasAccess :one
select (sqlc.arg(admin)::boolean or exists(select from discovery_config where sqlc.arg(member)::uuid=any(creators)) or exists(select from discoveries where owner_id=sqlc.arg(member)::uuid) or exists(select from role_assignments ra join roles r on r.id=ra.role_id and 'discovery'=any(r.scopes)
 where ra.discovery_id is not null and ra.revoked_at is null and assignment_active(ra.valid_from,ra.expires_at)
 and assignment_held(ra.member_id,ra.group_id,ra.holder_unit_id,sqlc.arg(member)::uuid)))::boolean;

-- name: MarkRead :exec
insert into discovery_reads(discovery_id,rev)values(sqlc.arg(id)::uuid,sqlc.arg(rev)::int) on conflict(tenant_id,discovery_id,member_id) do update set rev=greatest(discovery_reads.rev,excluded.rev);

-- name: SetArchived :exec
update discoveries set archived=sqlc.arg(archived)::boolean where id=sqlc.arg(id)::uuid;

-- name: Touch :exec
update discoveries set rev=rev+1,changed=now() where id=sqlc.arg(id)::uuid;
