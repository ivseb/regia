-- name: ProjectDoneLines :many
with v as (
    select element_id id from ext_work_package where project_id = sqlc.arg(project_id)::uuid
    union all select element_id from ext_milestone where project_id = sqlc.arg(project_id)::uuid)
select ('- ' || e.ref || ' ' || e.title || ': ' || coalesce(o.name, ''))::text as line
from v join elements e on e.tenant_id = app_tenant() and e.id = v.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where o.category = 'done' and e.resolved_at >= sqlc.arg(from_at) and e.resolved_at < sqlc.arg(to_at)
union all
select ('- passaggio a «' || (a.added->>'name') || '» il ' || to_char(a.created_at, 'DD/MM/YYYY'))::text
from activities a where a.element_id = sqlc.arg(project_id)::uuid and a.kind = 'state' and a.created_at >= sqlc.arg(from_at) and a.created_at < sqlc.arg(to_at);

-- name: ProjectNextLines :many
with v as (
    select element_id id from ext_work_package where project_id = sqlc.arg(project_id)::uuid
    union all select element_id from ext_milestone where project_id = sqlc.arg(project_id)::uuid)
select ('- ' || e.ref || ' ' || e.title
       || case when e.start_at > sqlc.arg(from_at) and e.start_at is distinct from e.due_at then ': inizio il ' || to_char(e.start_at, 'DD/MM/YYYY')
               else ': fine prevista il ' || to_char(e.due_at, 'DD/MM/YYYY') end)::text as line
from v join elements e on e.tenant_id = app_tenant() and e.id = v.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where coalesce(o.category, '') not in ('done', 'cancelled')
  and ((e.start_at > sqlc.arg(from_at) and e.start_at <= sqlc.arg(to_at)) or (e.due_at > sqlc.arg(from_at) and e.due_at <= sqlc.arg(to_at)))
order by coalesce(e.start_at, e.due_at), e.number;
