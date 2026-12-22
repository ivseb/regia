-- name: ElementTypeExists :one
select exists (select 1 from element_types where key = $1);

-- name: AddRelation :execrows
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), $1, rt.id, sqlc.arg(source_id), sqlc.arg(target_id), sqlc.narg(created_by) from relation_types rt where rt.key = sqlc.arg(rel_key)
on conflict do nothing;

-- name: RemoveRelation :execrows
delete from relations r using relation_types rt
where rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $1 and r.source_id = $2 and r.target_id = $3;

-- name: LinkedFrom :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, t.name as type_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_cat,
	coalesce((select a.supports_critical_function from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id), false)::boolean as critical
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join relations r on r.tenant_id = e.tenant_id and r.target_id = e.id where r.source_id = sqlc.arg(element_id)::uuid
  and r.type_id = (select id from relation_types where key = sqlc.arg(rel_key)::text)
  and e.deleted_at is null and (sqlc.arg(visible_only)::boolean = false or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())))
order by t.key, e.title limit 500;

-- name: LinkedTo :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, t.name as type_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_cat,
	coalesce((select a.supports_critical_function from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id), false)::boolean as critical
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join relations r on r.tenant_id = e.tenant_id and r.source_id = e.id where r.target_id = sqlc.arg(element_id)::uuid
  and r.type_id = (select id from relation_types where key = sqlc.arg(rel_key)::text)
  and e.deleted_at is null and (sqlc.arg(visible_only)::boolean = false or (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())))
order by t.key, e.title limit 500;

-- name: RoleHolders :many
select coalesce(sh.member_id::text, '')::text as member_id, coalesce(sh.group_id::text, '')::text as group_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id where sh.element_id = sqlc.arg(element_id)::uuid and r.key = sqlc.arg(key)::text;

-- name: HolderName :one
select sh.member_id, case when true then coalesce(m.display_name, g.name) end as name from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = sqlc.arg(element_id)::uuid and r.key = sqlc.arg(key)::text order by sh.member_id nulls last limit 1;
