-- name: PageVersions :many
select element_id::text as element_id, version, approved_version, controlled
from kb_pages where element_id = any(sqlc.arg(element_ids)::uuid[]);

-- name: RoleHoldersOf :many
select r.name as role, coalesce(m.display_name, g.name, u.name, '') as who
from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
left join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id
where sh.element_id = sqlc.arg(element_id)::uuid order by r.name, 2;

-- name: PageForApproval :one
select e.ref::text as key, v.title, sp.key as space, v.version, coalesce(a.display_name, '') as author, v.note, v.created_at, v.body, rq.stage
from approval_requests rq
join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id and et.key = sqlc.arg(page_type)
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
join page_versions v on v.tenant_id = e.tenant_id and v.element_id = e.id and v.version = k.version
left join members a on a.tenant_id = v.tenant_id and a.id = v.author_id
where rq.id::text = sqlc.arg(request_id);

-- name: ListVersions :many
select v.version, v.title, v.note, v.author_id, coalesce(a.display_name, '')::text as author, v.created_at, v.approved_at,
	coalesce(p.display_name, '')::text as approved_by, length(coalesce(v.body->>'md', ''))::int as size
from page_versions v
	left join members a on a.tenant_id = v.tenant_id and a.id = v.author_id
	left join members p on p.tenant_id = v.tenant_id and p.id = v.approved_by
where v.element_id = sqlc.arg(page_id)::uuid order by v.version desc limit 1000;

-- name: GetVersion :one
select v.version, v.title, v.note, v.author_id, coalesce(a.display_name, '')::text as author, v.created_at, v.approved_at,
	coalesce(p.display_name, '')::text as approved_by, length(coalesce(v.body->>'md', ''))::int as size, v.body
from page_versions v
	left join members a on a.tenant_id = v.tenant_id and a.id = v.author_id
	left join members p on p.tenant_id = v.tenant_id and p.id = v.approved_by
where v.element_id = sqlc.arg(page_id)::uuid and v.version = sqlc.arg(version)::int;
