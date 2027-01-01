-- name: BudgetScopeChain :many
with recursive up(id, parent_id, depth) as (
	select e.id, e.parent_id, 0 from elements e where e.id::text = $1
	union
	select e.id, e.parent_id, u.depth + 1 from up u
	left join ext_impact x on x.element_id = u.id
	join elements e on e.id = u.parent_id or e.id = x.request_id
	where u.depth < 30)
select u.id::text as id,
       coalesce((select pr.project_id::text from project_requests pr where pr.request_id = u.id and pr.carries_request_scope), '')::text as of_project,
       exists (select 1 from ext_project p where p.element_id = u.id) as is_project,
       exists (select 1 from budgets b where b.element_id = u.id and b.status = 'approved' and b.kind <> 'forecast') as has_budget
from up u order by u.depth;

-- name: ProjectRequestIDs :many
select request_id::text from project_requests where project_id::text = $1 and carries_request_scope order by created_at;

-- name: OverrunTitle :one
select coalesce(ref, '')::text as ref, title from elements where id::text = $1;

-- name: OverrunFreshRecipients :many
select m::text from unnest(sqlc.arg(members)::uuid[]) m
where not exists (select 1 from notifications x where x.member_id = m and x.kind = sqlc.arg(kind)::text
		and x.payload->>'event' = 'budget_overrun' and x.payload->>'element_id' = sqlc.arg(element_id)::text and x.payload->>'approved_cents' = sqlc.arg(approved_cents)::text)
  and conf_can_see((select e.confidential_root_id from elements e where e.id::text = sqlc.arg(element_id)::text), m);

-- name: ThresholdFreshRecipients :many
select m::text from unnest(sqlc.arg(members)::uuid[]) m
where not exists (select 1 from notifications x where x.member_id = m and x.kind = sqlc.arg(kind)::text
		and x.payload->>'event' = sqlc.arg(event)::text and x.payload->>'element_id' = sqlc.arg(element_id)::text
		and x.payload->>'approved_cents' = sqlc.arg(approved_cents)::text and (x.payload->>'percent')::int >= sqlc.arg(percent)::bigint)
  and conf_can_see((select e.confidential_root_id from elements e where e.id::text = sqlc.arg(element_id)::text), m);

-- name: ElementVisible :one
select coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false)::boolean as ok
from elements e where e.id::text = $1;
