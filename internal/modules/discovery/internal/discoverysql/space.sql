-- name: LoadHead :one
select d.id::text as id, d.title, d.goal, (case
 when d.owner_id=app_member() then 'owner'
 when discovery_admin(app_member()) then 'admin'
 else discovery_access_of(d.id, app_member()) end)::text as access, d.rev, d.archived, d.changed, d.title_by, d.goal_by, coalesce(d.naming_since>now()-interval '3 days',false)::boolean as naming,
 (coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev)::boolean as unread,
 (d.owner_id<>app_member() and discovery_access_of(d.id, app_member())='')::boolean as outside,
 coalesce((select m.display_name from members m where m.id=d.owner_id),'')::text as owner,
 exists(select from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member())::boolean as opened
from discoveries d where d.id=sqlc.arg(id)::uuid and discovery_visible(d.id);

-- name: LoadHeadForUpdate :one
select d.id::text as id, d.title, d.goal, (case
 when d.owner_id=app_member() then 'owner'
 when discovery_admin(app_member()) then 'admin'
 else discovery_access_of(d.id, app_member()) end)::text as access, d.rev, d.archived, d.changed, d.title_by, d.goal_by, coalesce(d.naming_since>now()-interval '3 days',false)::boolean as naming,
 (coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev)::boolean as unread,
 (d.owner_id<>app_member() and discovery_access_of(d.id, app_member())='')::boolean as outside,
 coalesce((select m.display_name from members m where m.id=d.owner_id),'')::text as owner,
 exists(select from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member())::boolean as opened
from discoveries d where d.id=sqlc.arg(id)::uuid and discovery_visible(d.id) for update;

-- name: CreateAndRepositories :one
select discovery_can_create(app_member(), sqlc.arg(requests)::boolean) as can_create,
 coalesce((select repositories from discovery_config),'{}')::text[] as repositories;

-- name: ListHeads :many
select d.id::text as id, d.title, left(d.goal,200)::text as goal, (case
 when d.owner_id=app_member() then 'owner'
 when discovery_admin(app_member()) then 'admin'
 else discovery_access_of(d.id, app_member()) end)::text as access, d.rev, d.archived, d.changed, d.title_by, d.goal_by, coalesce(d.naming_since>now()-interval '3 days',false)::boolean as naming,
 (coalesce((select r.rev from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member()),0)<d.rev)::boolean as unread,
 (d.owner_id<>app_member() and discovery_access_of(d.id, app_member())='')::boolean as outside,
 coalesce((select m.display_name from members m where m.id=d.owner_id),'')::text as owner,
 exists(select from discovery_reads r where r.discovery_id=d.id and r.member_id=app_member())::boolean as opened
from discoveries d where discovery_visible(d.id) and position(lower(sqlc.arg(query)::text) in lower(d.title))>0
order by outside,d.archived,d.changed desc,d.id limit 51 offset sqlc.arg(row_offset)::bigint;

-- name: CreatorMode :one
select coalesce((select creator_mode from discovery_config),'requests')::text;

-- name: ListCreators :many
select (case when c.member_id is not null then 'member' when c.group_id is not null then 'group' else 'unit' end)::text as kind,
 coalesce(c.member_id,c.group_id,c.holder_unit_id)::text as id, coalesce(m.display_name,g.name,u.name,'')::text as name
from discovery_creators c
left join members m on m.id=c.member_id left join groups g on g.id=c.group_id left join org_units u on u.id=c.holder_unit_id
order by kind, name, id;

-- name: ClearCreators :exec
delete from discovery_creators;

-- name: AddCreators :execrows
insert into discovery_creators(member_id,group_id,holder_unit_id)
select m.id,null::uuid,null::uuid from members m where m.id=any(sqlc.arg(members)::uuid[]) and m.status='active' and m.member_type='standard'
union all select null,g.id,null from groups g where g.id=any(sqlc.arg(groups)::uuid[])
union all select null,null,u.id from org_units u where u.id=any(sqlc.arg(units)::uuid[]) and not u.archived;

-- name: IsActiveStandardMember :one
select exists(select from members where id=sqlc.arg(id)::uuid and status='active' and member_type='standard');

-- name: CurrentMemberStillActive :one
select exists(select from members where id=app_member() and member_type='standard' and status='active' and (access_until is null or access_until>now()));

-- name: CreateSpace :one
insert into discoveries(owner_id,title,goal,title_by,naming_since)
select app_member(),sqlc.arg(title),sqlc.arg(goal),sqlc.arg(title_by),case when sqlc.arg(title_by)::text<>'person' then now() end
where sqlc.arg(admin)::boolean or discovery_can_create(app_member(), sqlc.arg(requests)::boolean) returning id::text;

-- name: SaveConfig :exec
insert into discovery_config(creator_mode,repositories) values(sqlc.arg(creator_mode),sqlc.arg(repositories)::text[])
on conflict(tenant_id) do update set creator_mode=excluded.creator_mode, repositories=excluded.repositories;

-- name: UpsertOverride :exec
insert into discovery_overrides(discovery_id,member_id,session_hash,reason,expires)
 select id,app_member(),sqlc.arg(session),sqlc.arg(reason),now()+interval '12 hours' from discoveries where id=sqlc.arg(id)::uuid
 on conflict(tenant_id,discovery_id,member_id,session_hash) do update set reason=excluded.reason,expires=excluded.expires;

-- name: Invitation :one
select discovery_access_of(sqlc.arg(id)::uuid, app_member())::text as access;

-- name: HasOverride :one
select exists(select from discovery_overrides where discovery_id=sqlc.arg(id)::uuid and member_id=app_member() and session_hash=sqlc.arg(session) and expires>now());

-- name: HasAccess :one
select (sqlc.arg(admin)::boolean or discovery_can_create(sqlc.arg(member)::uuid, sqlc.arg(requests)::boolean) or exists(select from discoveries where owner_id=sqlc.arg(member)::uuid) or exists(select from role_assignments ra join roles r on r.id=ra.role_id and 'discovery'=any(r.scopes)
 where ra.discovery_id is not null and ra.revoked_at is null and assignment_active(ra.valid_from,ra.expires_at)
 and assignment_held(ra.member_id,ra.group_id,ra.holder_unit_id,sqlc.arg(member)::uuid)))::boolean;

-- name: FirstRead :execrows
insert into discovery_reads(discovery_id,rev) values(sqlc.arg(id)::uuid,sqlc.arg(rev)::int)
on conflict(tenant_id,discovery_id,member_id) do nothing;

-- name: MarkRead :exec
insert into discovery_reads(discovery_id,rev)values(sqlc.arg(id)::uuid,sqlc.arg(rev)::int) on conflict(tenant_id,discovery_id,member_id) do update set rev=greatest(discovery_reads.rev,excluded.rev);

-- name: SetArchived :exec
update discoveries set archived=sqlc.arg(archived)::boolean where id=sqlc.arg(id)::uuid;

-- name: Touch :exec
update discoveries set rev=rev+1,changed=now() where id=sqlc.arg(id)::uuid;
