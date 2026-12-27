-- name: ReturnByID :many
select d.id::text as id, d.project_id::text as project_id, coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.ref end, '')::text as project_key, coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.title end, '')::text as project_title, d.request_id::text as request_id, coalesce(case when (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) then q.ref end, '')::text as request_key, coalesce(case when (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) then q.title end, '')::text as request_title,
	case when true then d.review_id::text end as review_id, d.outcome, d.reason, d.constraints_text, d.alternatives, d.from_phase, d.to_phase, d.status,
	coalesce(cm.display_name, '')::text as created_by, d.created_at, coalesce(dm.display_name, '')::text as decided_by, d.decided_at, d.decision_note, d.chosen_alternative, d.variation
	from demand_returns d
	join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id
	join elements q on q.tenant_id = d.tenant_id and q.id = d.request_id
	left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.created_by
	left join members dm on dm.tenant_id = d.tenant_id and dm.id = d.decided_by
	where d.id::text = sqlc.arg(id)::text;

-- name: ReturnsOfRequest :many
select d.id::text as id, d.project_id::text as project_id, coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.ref end, '')::text as project_key, coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.title end, '')::text as project_title, d.request_id::text as request_id, coalesce(case when (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) then q.ref end, '')::text as request_key, coalesce(case when (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) then q.title end, '')::text as request_title,
	case when true then d.review_id::text end as review_id, d.outcome, d.reason, d.constraints_text, d.alternatives, d.from_phase, d.to_phase, d.status,
	coalesce(cm.display_name, '')::text as created_by, d.created_at, coalesce(dm.display_name, '')::text as decided_by, d.decided_at, d.decision_note, d.chosen_alternative, d.variation
	from demand_returns d
	join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id
	join elements q on q.tenant_id = d.tenant_id and q.id = d.request_id
	left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.created_by
	left join members dm on dm.tenant_id = d.tenant_id and dm.id = d.decided_by
	where d.request_id::text = sqlc.arg(request_id)::text order by d.created_at desc;

-- name: OpenReturnsOfRequest :many
select d.id::text as id, d.project_id::text as project_id, coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.ref end, '')::text as project_key, coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.title end, '')::text as project_title, d.request_id::text as request_id, coalesce(case when (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) then q.ref end, '')::text as request_key, coalesce(case when (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) then q.title end, '')::text as request_title,
	case when true then d.review_id::text end as review_id, d.outcome, d.reason, d.constraints_text, d.alternatives, d.from_phase, d.to_phase, d.status,
	coalesce(cm.display_name, '')::text as created_by, d.created_at, coalesce(dm.display_name, '')::text as decided_by, d.decided_at, d.decision_note, d.chosen_alternative, d.variation
	from demand_returns d
	join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id
	join elements q on q.tenant_id = d.tenant_id and q.id = d.request_id
	left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.created_by
	left join members dm on dm.tenant_id = d.tenant_id and dm.id = d.decided_by
	where d.request_id::text = sqlc.arg(request_id)::text and d.status = 'open';

-- name: ReturnsOfProject :many
select d.id::text as id, d.project_id::text as project_id, coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.ref end, '')::text as project_key, coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.title end, '')::text as project_title, d.request_id::text as request_id, coalesce(case when (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) then q.ref end, '')::text as request_key, coalesce(case when (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id)) then q.title end, '')::text as request_title,
	case when true then d.review_id::text end as review_id, d.outcome, d.reason, d.constraints_text, d.alternatives, d.from_phase, d.to_phase, d.status,
	coalesce(cm.display_name, '')::text as created_by, d.created_at, coalesce(dm.display_name, '')::text as decided_by, d.decided_at, d.decision_note, d.chosen_alternative, d.variation
	from demand_returns d
	join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id
	join elements q on q.tenant_id = d.tenant_id and q.id = d.request_id
	left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.created_by
	left join members dm on dm.tenant_id = d.tenant_id and dm.id = d.decided_by
	where d.project_id::text = sqlc.arg(project_id)::text order by d.created_at desc;

-- name: ReturnReview :one
select coalesce(e.ref, '')::text as key, e.title, coalesce(r.outcome_label, '')::text as outcome_label, r.decision_note
from ext_review r join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id where r.element_id::text = sqlc.arg(id)::text;

-- name: RemapReturnPhase :exec
update demand_settings set return_phase = @phases::jsonb ->> lower(return_phase) where @phases::jsonb ? lower(return_phase);

-- name: RemapOpenReturns :exec
update demand_returns set from_phase = coalesce(@phases::jsonb ->> lower(from_phase), from_phase),
    to_phase = coalesce(@phases::jsonb ->> lower(to_phase), to_phase)
where decided_at is null and (@phases::jsonb ? lower(from_phase) or @phases::jsonb ? lower(to_phase));
