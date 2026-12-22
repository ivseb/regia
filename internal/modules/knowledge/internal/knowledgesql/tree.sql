-- name: TreeAll :many
select e.id::text as id, e.ref::text as key, e.title, e.parent_id as parent_id, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(k.controlled, false)::bool as controlled, e.updated_at, coalesce(pr.ref, '')::text as project_key, coalesce(pr.title, '')::text as project_title
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'page'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
left join lateral (select p.ref, p.title from ext_deliverable d join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id
	where d.tenant_id = e.tenant_id and d.kb_page_id = e.id and d.internal and p.deleted_at is null
	  and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) limit 1) pr on true
where e.space_id = sqlc.arg(space_id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
order by e.rank collate "C" nulls last, e.number;

-- name: TreeRecent :many
select e.id::text as id, e.ref::text as key, e.title, e.parent_id as parent_id, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(k.controlled, false)::bool as controlled, e.updated_at, coalesce(pr.ref, '')::text as project_key, coalesce(pr.title, '')::text as project_title
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'page'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
left join lateral (select p.ref, p.title from ext_deliverable d join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id
	where d.tenant_id = e.tenant_id and d.kb_page_id = e.id and d.internal and p.deleted_at is null
	  and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) limit 1) pr on true
where e.space_id = sqlc.arg(space_id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
order by e.updated_at desc, e.id limit 12;

-- name: TreePaged :many
select e.id::text as id, e.ref::text as key, e.title, e.parent_id as parent_id, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(k.controlled, false)::bool as controlled, e.updated_at, coalesce(pr.ref, '')::text as project_key, coalesce(pr.title, '')::text as project_title
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'page'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
left join lateral (select p.ref, p.title from ext_deliverable d join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id
	where d.tenant_id = e.tenant_id and d.kb_page_id = e.id and d.internal and p.deleted_at is null
	  and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) limit 1) pr on true
where e.space_id = sqlc.arg(space_id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
and (case
	when sqlc.arg(search)::text <> '' then (strpos(lower(e.title), lower(sqlc.arg(search)::text)) > 0 or strpos(lower(e.ref), lower(sqlc.arg(search)::text)) > 0)
	when sqlc.arg(parent)::text <> '' then e.parent_id = (select p.id from elements p where p.space_id = sqlc.arg(space_id)::uuid and p.ref = sqlc.arg(parent)::text and p.deleted_at is null and not p.is_draft
		and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)))
	else e.parent_id is null end)
order by e.rank collate "C" nulls last, e.number limit sqlc.arg(max_rows) offset sqlc.arg(skip);

-- name: TreeFolders :many
select distinct e.parent_id::text as parent_id from elements e
join element_types t on t.id = e.type_id and t.tenant_id = e.tenant_id and t.key = 'page'
where e.space_id = sqlc.arg(space_id)::uuid and e.parent_id = any(sqlc.arg(parent_ids)::uuid[]) and e.deleted_at is null and not e.is_draft
 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));
