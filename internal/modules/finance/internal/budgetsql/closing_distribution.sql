-- name: NextPeriod :one
select id, name from budget_periods where start_date > $1 order by start_date limit 1;

-- name: AllocationPeriodID :one
select period_id from budget_allocations where id::text = $1;

