-- name: ChangeStateName :one
select coalesce(o.name, '')::text as name from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id = $1;

-- name: PendingApprovers :many
select distinct coalesce(m.display_name, g.name, b.name)::text as name from approval_requests rq
join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id and st.decision = 'pending'
join approval_step_assignees a on a.tenant_id = st.tenant_id and a.step_id = st.id
left join members m on m.tenant_id = a.tenant_id and m.id = a.member_id
left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
left join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
where rq.element_id = sqlc.arg(element_id)::uuid and rq.status = 'pending' and coalesce(m.display_name, g.name, b.name) is not null
order by 1 limit 4;

-- name: ChangeManagerNames :many
select distinct coalesce(m.display_name, g.name)::text as name from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'change_manager'
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = sqlc.arg(element_id)::uuid and coalesce(m.display_name, g.name) is not null order by 1 limit 4;

-- name: ChangeWindowFields :one
select coalesce(fields->>'finestra_inizio', '')::text as window_start, coalesce(fields->>'strategia_rollback', '')::text as rollback from elements where id = $1;

-- name: ApplicationServiceNames :many
select name from application_release_services where application_element_id = sqlc.arg(application_id)::uuid and archived_at is null order by lower(name);

-- name: PipelineSeen :one
select count(*)::int as releases, coalesce(max(r.released_at), 'epoch'::timestamptz) as last_at,
	coalesce((array_agg(sv.name order by r.released_at desc))[1], '')::text as service
from releases r join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
where r.manual_at is null and (sv.id::text = sqlc.arg(service_id)::text or (sqlc.arg(service_id)::text = '' and sv.application_element_id = sqlc.arg(application_id)::uuid));

-- name: PlanDuplicateExists :one
select exists (select 1 from release_plans q, release_plans p where p.id = sqlc.arg(id) and q.id <> p.id and q.status = 'planned'
	and lower(q.version) = lower(sqlc.arg(version)::text) and coalesce(q.environment, '') = coalesce(p.environment, '')
	and q.application_id is not distinct from p.application_id and q.space_id is not distinct from p.space_id
	and q.service_id is not distinct from p.service_id);

-- name: UpdatePlan :exec
update release_plans set version = sqlc.arg(version), change_id = sqlc.narg(change_id), planned_for = sqlc.narg(planned_for)::text::date, note = sqlc.arg(note),
	window_start = sqlc.narg(window_start), window_end = sqlc.narg(window_end), updated_at = now() where id = sqlc.arg(id);

-- name: MarkReleaseManual :exec
update releases set manual_by = sqlc.narg(manual_by)::uuid, manual_at = now(), manual_reason = sqlc.arg(manual_reason)::text, updated_at = now() where id = sqlc.arg(id);

-- name: PlanStatus :one
select status from release_plans where id = $1;

-- name: ReleasePlanTaken :one
select exists (select 1 from release_plans where release_id = $1);

-- name: ApplicationCode :one
select a.code from elements e left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id where e.id = $1;

-- name: ServiceNameTaken :one
select exists (select 1 from services where lower(name) = sqlc.arg(name)::text and application_element_id is distinct from sqlc.arg(application_id)::uuid);
