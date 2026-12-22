-- name: ListViews :many
select v.id::text as id, v.page::text as page, v.name, v.kind, v.query, v.settings, v.scope, case when true then v.group_id::text end as group_id, g.name as group_name,
       case when true then v.owner_id::text end as owner_id, o.display_name as owner_name, (v.owner_id = sqlc.arg(member_id)::uuid)::boolean as mine,
       exists (select 1 from view_favorites f where f.tenant_id = v.tenant_id and f.member_id = sqlc.arg(member_id)::uuid and f.view_id = v.id) as favorite,
       exists (select 1 from view_defaults d where d.tenant_id = v.tenant_id and d.view_id = v.id and d.member_id = sqlc.arg(member_id)::uuid) as default_me,
       exists (select 1 from view_defaults d where d.tenant_id = v.tenant_id and d.view_id = v.id and d.member_id is null) as default_tenant,
       v.updated_at
from views v
left join groups g on g.tenant_id = v.tenant_id and g.id = v.group_id
left join members o on o.tenant_id = v.tenant_id and o.id = v.owner_id
where v.system_key is null and v.page is not null
  and (v.scope = 'tenant' or v.owner_id = sqlc.arg(member_id)::uuid
       or (v.scope = 'group' and member_in_group(sqlc.arg(member_id)::uuid, v.group_id)))
  and (sqlc.arg(page)::text = '' or v.page = sqlc.arg(page)::text)
order by lower(v.name), v.created_at;

-- name: GetView :many
select v.id::text as id, v.page::text as page, v.name, v.kind, v.query, v.settings, v.scope, case when true then v.group_id::text end as group_id, g.name as group_name,
       case when true then v.owner_id::text end as owner_id, o.display_name as owner_name, (v.owner_id = sqlc.arg(member_id)::uuid)::boolean as mine,
       exists (select 1 from view_favorites f where f.tenant_id = v.tenant_id and f.member_id = sqlc.arg(member_id)::uuid and f.view_id = v.id) as favorite,
       exists (select 1 from view_defaults d where d.tenant_id = v.tenant_id and d.view_id = v.id and d.member_id = sqlc.arg(member_id)::uuid) as default_me,
       exists (select 1 from view_defaults d where d.tenant_id = v.tenant_id and d.view_id = v.id and d.member_id is null) as default_tenant,
       v.updated_at
from views v
left join groups g on g.tenant_id = v.tenant_id and g.id = v.group_id
left join members o on o.tenant_id = v.tenant_id and o.id = v.owner_id
where v.system_key is null and v.page is not null
  and (v.scope = 'tenant' or v.owner_id = sqlc.arg(member_id)::uuid
       or (v.scope = 'group' and member_in_group(sqlc.arg(member_id)::uuid, v.group_id))
       or (sqlc.arg(admin)::boolean and sqlc.arg(id)::uuid is not null and v.scope = 'group'))
  and v.id = sqlc.arg(id)::uuid;

-- name: GroupShareAllowed :one
select (exists (select 1 from groups g where g.id = sqlc.arg(group_id)::uuid)
	and (sqlc.arg(admin)::boolean or member_in_group(sqlc.arg(member_id)::uuid, sqlc.arg(group_id)::uuid)))::boolean as allowed;

-- name: CountOwnedViews :one
select count(*) from views where owner_id = sqlc.arg(member_id)::uuid and page is not null;

-- name: InsertView :one
insert into views (tenant_id, name, kind, query, settings, owner_id, shared, scope, group_id, page)
values (app_tenant(), sqlc.arg(name)::text, sqlc.arg(kind)::text, sqlc.arg(query)::text, sqlc.arg(settings)::jsonb, sqlc.arg(member_id)::uuid, sqlc.arg(shared)::boolean, sqlc.arg(scope)::text, sqlc.narg(group_id)::uuid, sqlc.arg(page)::text) returning id::text as id;

-- name: UpdateView :exec
update views set name = sqlc.arg(name)::text, kind = sqlc.arg(kind)::text, query = sqlc.arg(query)::text, settings = sqlc.arg(settings)::jsonb, scope = sqlc.arg(scope)::text, group_id = sqlc.narg(group_id)::uuid,
	shared = sqlc.arg(scope)::text <> 'private', updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: DeleteOthersDefaults :exec
delete from view_defaults where view_id = sqlc.arg(view_id)::uuid and member_id is distinct from sqlc.narg(owner_id)::uuid;

-- name: DeleteOthersFavorites :exec
delete from view_favorites where view_id = sqlc.arg(view_id)::uuid and member_id is distinct from sqlc.narg(owner_id)::uuid;

-- name: DeleteView :exec
delete from views where id = sqlc.arg(id)::uuid;

-- name: DeleteFavorite :exec
delete from view_favorites where view_id = sqlc.arg(view_id)::uuid and member_id = sqlc.arg(member_id)::uuid;

-- name: AddFavorite :exec
insert into view_favorites (tenant_id, member_id, view_id, position)
values (app_tenant(), sqlc.arg(member_id)::uuid, sqlc.arg(view_id)::uuid, coalesce((select max(position) + 1 from view_favorites where member_id = sqlc.arg(member_id)::uuid), 0))
on conflict do nothing;

-- name: DeleteDefault :exec
delete from view_defaults where page = sqlc.arg(page)::text and member_id is not distinct from sqlc.narg(member_id)::uuid;

-- name: InsertDefault :exec
insert into view_defaults (tenant_id, page, member_id, view_id) values (app_tenant(), sqlc.arg(page)::text, sqlc.narg(member_id)::uuid, sqlc.arg(view_id)::uuid);

-- name: FavoriteViews :many
select v.id::text as id, v.page::text as page, v.name, v.query
from view_favorites f join views v on v.tenant_id = f.tenant_id and v.id = f.view_id
where f.member_id = sqlc.arg(member_id)::uuid and v.page is not null
  and (v.scope = 'tenant' or v.owner_id = sqlc.arg(member_id)::uuid
       or (v.scope = 'group' and member_in_group(sqlc.arg(member_id)::uuid, v.group_id)))
order by f.position, f.created_at;

-- name: ShareGroups :many
select g.id::text as id, g.name from groups g
where sqlc.arg(admin)::boolean or member_in_group(sqlc.arg(member_id)::uuid, g.id)
order by lower(g.name);
