-- name: Dependencies :many
select d.id, d.project_id, p.ref::text as project_ref, p.title as project_title,
       d.item_id, i.ref as item_ref, i.title as item_title, i.start_at,
       d.milestone_id, m.ref::text as milestone_ref, m.title as milestone_title, m.due_at,
       case when xm.baseline_date is not null then xm.baseline_date::timestamp with time zone end as baseline_date, coalesce(mo.category, '') as milestone_state,
       q.id as provider_id, q.ref::text as provider_ref, q.title as provider_title,
       case when d.need_by is not null then d.need_by::timestamp with time zone end as need_by, d.note,
       case when d.alerted_end is not null then d.alerted_end::timestamp with time zone end as alerted_end
from project_dependencies d
join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
left join elements i on i.tenant_id = d.tenant_id and i.id = d.item_id and i.deleted_at is null and (i.confidential_root_id is null or conf_viewer_ok(i.confidential_root_id))
left join spaces iss on iss.tenant_id = i.tenant_id and iss.id = i.space_id
join elements m on m.tenant_id = d.tenant_id and m.id = d.milestone_id and m.deleted_at is null and (m.confidential_root_id is null or conf_viewer_ok(m.confidential_root_id))
join spaces ms on ms.tenant_id = m.tenant_id and ms.id = m.space_id
left join options mo on mo.tenant_id = m.tenant_id and mo.id = m.state_id
join ext_milestone xm on xm.tenant_id = d.tenant_id and xm.element_id = d.milestone_id
join elements q on q.tenant_id = xm.tenant_id and q.id = xm.project_id and q.deleted_at is null and (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id))
join spaces qs on qs.tenant_id = q.tenant_id and qs.id = q.space_id
where d.project_id = any(sqlc.arg(project_ids)::uuid[]) or xm.project_id = any(sqlc.arg(project_ids)::uuid[])
order by case when sqlc.arg(ordered)::boolean then m.due_at end nulls last,
         case when sqlc.arg(ordered)::boolean then d.created_at end;

-- name: MilestoneProject :one
select project_id from ext_milestone where element_id = $1;

-- name: AddDependency :one
insert into project_dependencies (tenant_id, project_id, item_id, milestone_id, need_by, note, created_by)
values (app_tenant(), sqlc.arg(project_id), sqlc.narg(item_id), sqlc.arg(milestone_id), sqlc.narg(need_by)::text::date, sqlc.arg(note), sqlc.narg(created_by)) returning id;

-- name: DeleteDependency :execrows
delete from project_dependencies where id = $1 and project_id = $2;

-- name: Candidates :many
select m.id as milestone_id, m.ref::text as milestone_ref, m.title as milestone_title,
       q.id as project_id, q.ref::text as project_ref, q.title as project_title,
m.due_at, coalesce(mo.category, '') as state_category, coalesce(xq.program_id is not null and xq.program_id = xp.program_id, false)::boolean as same_program
from ext_milestone xm
join elements m on m.tenant_id = xm.tenant_id and m.id = xm.element_id and m.deleted_at is null and (m.confidential_root_id is null or conf_viewer_ok(m.confidential_root_id))
join spaces ms on ms.tenant_id = m.tenant_id and ms.id = m.space_id
left join options mo on mo.tenant_id = m.tenant_id and mo.id = m.state_id
join elements q on q.tenant_id = xm.tenant_id and q.id = xm.project_id and q.deleted_at is null and (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) and not q.is_draft
join spaces qs on qs.tenant_id = q.tenant_id and qs.id = q.space_id
left join options qo on qo.tenant_id = q.tenant_id and qo.id = q.state_id
left join ext_project xq on xq.tenant_id = q.tenant_id and xq.element_id = q.id
left join ext_project xp on xp.tenant_id = xm.tenant_id and xp.element_id = $1
where xm.project_id <> $1 and coalesce(mo.category, '') not in ('done', 'cancelled') and coalesce(qo.category, '') not in ('done', 'cancelled')
order by same_program desc, m.due_at nulls last, q.number, m.number limit 300;

-- name: ClearAlert :exec
update project_dependencies set alerted_end = null where id = $1;

-- name: SetAlert :exec
update project_dependencies set alerted_end = sqlc.arg(alerted_end)::text::date where id = sqlc.arg(id);
