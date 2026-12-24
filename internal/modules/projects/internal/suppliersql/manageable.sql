-- name: OwnEpics :many
select id::text from elements where id = any(sqlc.arg(ids)::uuid[]) and parent_id = sqlc.arg(parent_id);

-- name: HasRequest :one
select exists (select 1 from project_requests where project_id = $1 and request_id = $2);

-- name: OriginRequest :one
select request_id::text from project_requests where project_id = $1 order by created_at, request_id limit 1;

-- name: StartedParts :one
select count(*) from ext_work_package w
join ext_impact x on x.tenant_id = w.tenant_id and x.element_id = coalesce(w.impact_id, w.restart_impact_id) and x.request_id = $2
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where w.project_id = $1 and coalesce(o.category, '') in ('in_progress', 'done');

-- name: LockRequest :exec
select id from elements where id = $1 for update;

-- name: DetachRequest :exec
delete from project_requests where project_id = $1 and request_id = $2;

-- name: DeliverableStatus :one
select status from ext_deliverable where element_id = $1;

-- name: ClearDue :exec
update elements set start_at = null, due_at = null where id = $1;

-- name: SetMilestone :exec
update ext_deliverable set milestone_id = $2 where element_id = $1;

-- name: BumpVersion :exec
update elements set version = version + 1, updated_by = $2 where id = $1;
