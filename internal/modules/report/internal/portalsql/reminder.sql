-- name: LastNudge :one
select case when true then (select max(created_at) from notifications
where element_id = sqlc.arg(element_id)::uuid and actor_id = sqlc.arg(actor_id)::uuid and kind = sqlc.arg(kind) and payload->>'event' = 'follow_nudge') end as last_at;

-- Ultimo status report inviato di un progetto, nella parte che il portale mostra. Il perimetro di visibilità è
-- quello dei report (elemento non riservato o visibile a chi guarda).
-- name: LastSubmittedReport :one
select r.period_end, r.submitted_at, r.overall, r.summary->>'summary' as summary
from status_reports r
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where r.element_id = $1 and r.status = 'submitted' order by r.period_end desc limit 1;
