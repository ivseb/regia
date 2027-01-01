-- name: OpenReturnExists :one
select exists (select 1 from demand_returns where request_id::text = sqlc.arg(request_id)::text and status = 'open')::boolean as found;

-- name: ReviewOfProject :one
select element_id::text as id from ext_review where element_id::text = sqlc.arg(review_id)::text and project_id::text = sqlc.arg(project_id)::text;

-- name: InsertReturn :one
insert into demand_returns (tenant_id, project_id, request_id, review_id, outcome, reason, constraints_text, alternatives, from_phase, to_phase, created_by)
values (app_tenant(), sqlc.arg(project_id)::uuid, sqlc.arg(request_id)::uuid, sqlc.narg(review_id)::uuid, sqlc.arg(outcome)::text, sqlc.arg(reason)::text, sqlc.arg(constraints)::text, sqlc.arg(alternatives)::jsonb,
	sqlc.arg(from_phase)::text, sqlc.arg(to_phase)::text, sqlc.narg(created_by)::uuid) returning id::text as id;

-- name: LockReturn :exec
select 1 from demand_returns where id::text = sqlc.arg(id)::text for update;

-- name: RaiseEstimate :one
update ext_demand set estimate_high_cents = estimate_high_cents + sqlc.arg(extra_cents)::bigint where element_id::text = sqlc.arg(request_id)::text and estimate_high_cents is not null
returning (estimate_high_cents - sqlc.arg(extra_cents)::bigint)::bigint as before;

-- name: DecideReturn :exec
update demand_returns set status = sqlc.arg(status)::text, decided_by = sqlc.narg(decided_by)::uuid, decided_at = now(), decision_note = sqlc.arg(note)::text,
	chosen_alternative = sqlc.narg(chosen_alternative)::int, variation = sqlc.narg(variation)::jsonb
where id::text = sqlc.arg(id)::text;

-- name: OpenReturnOfProject :one
select id::text as id from demand_returns where project_id::text = sqlc.arg(project_id)::text and status = 'open' limit 1;

-- name: OpenReturnOfProjectExists :one
select exists (select 1 from demand_returns where project_id::text = sqlc.arg(project_id)::text and status = 'open')::boolean as found;

-- name: CloseReturnByAdmin :exec
update demand_returns set status = 'closed', decided_by = sqlc.narg(decided_by)::uuid, decided_at = now(), decision_note = sqlc.arg(note)::text where id::text = sqlc.arg(id)::text;

-- name: RequestsOfProject :many
-- others_open: la richiesta ha un altro progetto ancora in lavorazione.
select pr.request_id::text as request_id, pr.carries_request_scope,
	exists (select 1 from project_requests x
		join elements p on p.tenant_id = x.tenant_id and p.id = x.project_id and p.deleted_at is null
		left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
		where x.tenant_id = pr.tenant_id and x.request_id = pr.request_id and x.project_id <> pr.project_id
			and coalesce(o.category, '') not in ('done', 'cancelled'))::boolean as others_open
from project_requests pr where pr.project_id::text = sqlc.arg(project_id)::text order by pr.created_at;

-- name: ReturnSettings :one
select return_phase, business_closes from demand_settings;

-- name: SaveBusinessCloses :exec
insert into demand_settings (tenant_id, business_closes, updated_by, updated_at) values (app_tenant(), sqlc.arg(business_closes)::boolean, sqlc.narg(updated_by)::uuid, now())
on conflict (tenant_id) do update set business_closes = excluded.business_closes, updated_by = excluded.updated_by, updated_at = now();

-- name: DaysToPlan :many
select id, days, note, decided_at from days_to_plan where project_id = $1 order by decided_at;

-- name: PlanUpdated :execrows
update demand_returns set plan_updated_at = now(), plan_updated_by = sqlc.narg(member_id)
where project_id = sqlc.arg(project_id)::uuid and id in (select d.id from days_to_plan d);

-- name: ActiveMembers :many
select id, display_name from members where id = any(sqlc.arg(ids)::uuid[]) and status = 'active' order by display_name;

-- name: SaveReturnPhase :exec
insert into demand_settings (tenant_id, return_phase, updated_by, updated_at) values (app_tenant(), sqlc.narg(return_phase)::text, sqlc.narg(updated_by)::uuid, now())
on conflict (tenant_id) do update set return_phase = excluded.return_phase, updated_by = excluded.updated_by, updated_at = now();

-- name: NegativeReviewProposals :many
select r.element_id::text as review_id, coalesce(e.ref, '')::text as key, e.title, coalesce(r.outcome_label, '')::text as outcome_label, r.decision_note, (r.work_package_id is not null)::boolean as work_package
from ext_review r join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id
where r.project_id::text = sqlc.arg(project_id)::text and r.stage = 'concluded' and r.outcome_polarity = 'negative' and r.superseded_by is null
  and not exists (select 1 from demand_returns d where d.review_id = r.element_id)
order by r.decided_at desc nulls last;
