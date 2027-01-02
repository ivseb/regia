-- name: AcceptanceCycle :one
select s.id, s.name, s.acceptance_status, m.display_name, s.acceptance_signed_at
from test_sets s left join members m on m.tenant_id = s.tenant_id and m.id = s.acceptance_signed_by
where s.origin in ('native', 'import') and s.cycle_kind = any(sqlc.arg(kinds)::text[]) and s.application_element_id::text = sqlc.arg(app_id)::text
  and lower(s.release) = lower(sqlc.arg(version)::text)
  and (cardinality(sqlc.arg(numbers)::text[]) = 0 or s.change_number = '' or s.change_number = any(sqlc.arg(numbers)::text[]))
order by (s.change_number = any(sqlc.arg(numbers)::text[])) desc, s.first_seen_at desc, s.id desc limit 1;

-- name: AcceptanceCaseCounts :one
select count(*) filter (where status = 'failed') as failed, count(*) filter (where status = 'blocked') as blocked,
	count(*) filter (where status in ('no_run', 'not_completed')) as not_run from test_set_items where test_set_id::text = $1;

-- name: PlannedAcceptance :one
with plans as (select p.anchor_id,s.change_number from acceptance_plans p join test_sets s on s.id=p.anchor_id
 where s.application_element_id::text=sqlc.arg(app_id)::text and lower(s.release)=lower(sqlc.arg(version)::text)),
 matched as (select * from plans where (cardinality(sqlc.arg(numbers)::text[])=0 or change_number='' or change_number=any(sqlc.arg(numbers)::text[])))
 select exists(select from plans) as plan_exists,
 ((exists(select from matched) and not exists(select from matched m where acceptance_uncovered(m.anchor_id)
 or exists(select from acceptance_gaps(m.anchor_id)))))::bool as plan_valid,
 exists(select from matched m join acceptance_targets t on t.anchor_id=m.anchor_id
 join acceptance_conditions c on c.cycle_id=t.cycle_id where t.mandatory and c.closed_at is null) as plan_residual;
