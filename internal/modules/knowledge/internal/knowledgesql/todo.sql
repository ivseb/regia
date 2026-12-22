-- name: MyReadings :many
select e.ref::text as key, e.title, s.key as space_key, c.name, c.version, case when true then c.due_date::text end as due, coalesce(c.due_date < current_date, false)::bool as overdue
from kb_read_campaigns c
join elements e on e.tenant_id = c.tenant_id and e.id = c.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join kb_read_targets t on t.tenant_id = c.tenant_id and t.campaign_id = c.id and t.member_id::text = sqlc.arg(member_id)
where c.status = 'active' and e.space_id = any(sqlc.arg(space_ids)::uuid[])
  and not exists (select 1 from kb_read_confirms f where f.campaign_id = c.id and f.member_id = t.member_id and f.version >= c.version)
order by c.due_date nulls last, c.created_at limit sqlc.arg(max_rows);

-- name: ReviewQueue :many
select e.ref::text as key, e.title, s.key as space_key, s.name as space_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_category,
       coalesce(k.controlled, false) as controlled, e.updated_at, coalesce(m.display_name, '') as updated_by
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'page'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
left join members m on m.tenant_id = e.tenant_id and m.id = e.updated_by
where e.space_id = any(sqlc.arg(space_ids)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
  and o.category = 'in_progress' and exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key in ('doc_reviewer', 'doc_approver')
	where sh.element_id = e.id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))
order by e.updated_at limit sqlc.arg(max_rows);
