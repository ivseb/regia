-- name: CountElementHistory :one
select
    (select count(*) from elements where parent_id = @element_id::uuid and deleted_at is null) as children,
    (select count(*) from comments where element_id = @element_id::uuid and deleted_at is null) as comments,
    (select count(*) from attachments where element_id = @element_id::uuid) as attachments,
    (select count(*) from approval_requests where element_id = @element_id::uuid) as approvals,
    (select count(*) from work_logs where element_id = @element_id::uuid) as work_logs,
    (select count(*) from grc_evidence_controls where control_element_id = @element_id::uuid) as evidence,
    (select count(*) from deployments where application_element_id = @element_id::uuid) as deployments;

-- name: CountElementRelations :one
select count(*) from relations where source_id = @element_id::uuid or target_id = @element_id::uuid;

-- name: DeleteElementRelations :execrows
delete from relations where source_id = @element_id::uuid or target_id = @element_id::uuid;

-- name: MarkElementDeleted :exec
update elements set deleted_at = now(), version = version + 1, updated_by = sqlc.narg(member_id)::uuid
    where id = @element_id::uuid and deleted_at is null;
