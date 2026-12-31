-- name: NextPeriod :one
select id, name from budget_periods where start_date > $1 order by start_date limit 1;

-- name: AllocationPeriodID :one
select period_id from budget_allocations where id::text = $1;


-- name: OpenFund :one
select exists (select 1 from budget_funds where id::text = sqlc.arg(id)::text and not archived)::boolean;
