-- name: ProcessKeyOfVersion :one
select p.key from process_versions v
join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id where v.id = @version_id::uuid;

-- name: StatesVisited :many
select distinct n::text as name from activities a,
    lateral (values (a.added->>'name'), (a.removed->>'name')) v(n)
where a.element_id = @element_id::uuid and a.kind = 'state' and n is not null;

-- name: CountPendingApprovals :one
select count(*) from approval_requests where element_id = @element_id::uuid and status = 'pending';

-- name: ElementRequesterName :one
select coalesce(m.display_name, '')::text from elements e join members m on m.id = e.reporter_id where e.id = @element_id::uuid;

-- name: CancelPendingApprovals :execrows
update approval_requests set status = 'cancelled', closed_at = now() where element_id = @element_id::uuid and status = 'pending';
