-- name: SetDue :exec
update elements set start_at = $2, due_at = $2 where id = $1;

-- name: AddDeliverable :exec
insert into ext_deliverable (tenant_id, element_id, project_id, work_package_id, milestone_id)
values (app_tenant(), $1, $2, $3, $4);

-- name: DeliverableParents :one
select project_id::text, work_package_id from ext_deliverable where element_id = $1;

-- name: Deliver :execrows
update ext_deliverable set status = 'delivered', delivered_by = $2, delivered_at = now(), delivery_note = $3,
decided_by = null, decided_at = null, decision_note = '' where element_id = $1 and status in ('pending', 'rejected');

-- name: DecideDeliverable :execrows
update ext_deliverable set status = $2, decided_by = $3, decided_at = now(), decision_note = $4
where element_id = $1 and status = 'delivered';

-- name: CancelDeliverable :exec
update ext_deliverable set status = 'cancelled' where element_id = $1 and status <> 'accepted';
