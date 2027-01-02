-- name: HomeRecent :many
select e.ref::text as key, e.title, s.key as space_key, s.name as space_name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(k.controlled, false)::bool as controlled, e.updated_at, coalesce(m.display_name, '')::text as updated_by
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'page'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
left join members m on m.tenant_id = e.tenant_id and m.id = e.updated_by
where e.space_id = any(sqlc.arg(space_ids)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
order by e.updated_at desc limit 15;


-- name: HomeReviewDue :many
select e.ref::text as key, e.title, s.key as space_key, s.name as space_name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(k.controlled, false)::bool as controlled, e.updated_at, coalesce(m.display_name, '')::text as updated_by
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'page'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
left join members m on m.tenant_id = e.tenant_id and m.id = e.updated_by
where e.space_id = any(sqlc.arg(space_ids)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
  and k.controlled and k.next_review <= current_date + 30
order by k.next_review limit sqlc.arg(max_rows);


-- name: HomeToReview :many
select e.ref::text as key, e.title, s.key as space_key, s.name as space_name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(k.controlled, false)::bool as controlled, e.updated_at, coalesce(m.display_name, '')::text as updated_by
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'page'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
left join members m on m.tenant_id = e.tenant_id and m.id = e.updated_by
where e.space_id = any(sqlc.arg(space_ids)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
  and o.category = 'in_progress' and exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key in ('doc_reviewer', 'doc_approver')
	where sh.element_id = e.id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid))
order by e.updated_at desc limit sqlc.arg(max_rows);
