-- name: LoadPageExtension :one
select version, controlled, review_months, next_review, approved_version, template_key from kb_pages where element_id = sqlc.arg(page_id)::uuid;


-- name: LockPageExtension :one
select version, controlled, review_months, next_review, approved_version, template_key from kb_pages where element_id = sqlc.arg(page_id)::uuid for update;


-- name: PageHeader :one
select e.body, coalesce(c.display_name, '')::text as created_by, coalesce(u.display_name, '')::text as updated_by
from elements e
left join members c on c.tenant_id = e.tenant_id and c.id = e.created_by
left join members u on u.tenant_id = e.tenant_id and u.id = e.updated_by
where e.id = sqlc.arg(id)::uuid;


-- name: PagePath :many
with recursive up(id, parent_id, depth) as (
	select e.id, e.parent_id, 0 from elements e where e.id = sqlc.arg(id)::uuid
	union all
	select p.id, p.parent_id, up.depth + 1 from elements p join up on p.id = up.parent_id
	where up.depth < 20 and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
)
select e.ref::text as key, e.title from up
join elements e on e.id = up.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where up.depth > 0 order by up.depth desc;


-- name: PageChildren :many
select e.ref::text as key, e.title from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.parent_id = sqlc.arg(parent_id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
order by e.rank collate "C" nulls last, e.number limit 500;


-- name: RolePeople :many
select coalesce(sh.member_id::text, sh.group_id::text)::text as id, coalesce(m.display_name, g.name, '')::text as name
from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)::text
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = sqlc.arg(element_id)::uuid order by 2;

