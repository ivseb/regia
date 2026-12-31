-- name: SetPeriodClosing :exec
update budget_periods set status = 'closing' where id = $1;

-- name: RootNodeID :one
select id from budget_allocations where period_id = $1 and kind = 'root';

-- name: InsertRootNode :exec
insert into budget_allocations (tenant_id, id, period_id, kind, name, created_by) values (app_tenant(), $1, $2, 'root', $3, $4);

-- name: FindMirrorNode :one
select id from budget_allocations where period_id = sqlc.arg(period_id) and kind = sqlc.arg(kind)
  and fund_id is not distinct from sqlc.narg(fund_id)::uuid and org_unit_id is not distinct from sqlc.narg(org_unit_id)::uuid and element_id is not distinct from sqlc.narg(element_id)::uuid
  and nature is not distinct from sqlc.narg(nature)::text and funding_source_id is not distinct from sqlc.narg(funding_source_id)::uuid;

-- name: InsertMirrorNode :exec
-- La nota si copia dal database: quella letta nel nodo è vuota se l'elemento è riservato per chi chiude.
insert into budget_allocations (tenant_id, id, period_id, parent_id, kind, org_unit_id, element_id, nature, funding_source_id, cost_category_id, end_policy, note, created_by, fund_id, name)
values (app_tenant(), sqlc.arg(id), sqlc.arg(period_id), sqlc.arg(parent_id), sqlc.arg(kind), sqlc.narg(org_unit_id), sqlc.narg(element_id), sqlc.narg(nature),
  sqlc.narg(funding_source_id), sqlc.narg(cost_category_id), sqlc.narg(end_policy),
  coalesce((select o.note from budget_allocations o where o.id::text = sqlc.arg(source_id)::text), ''), sqlc.narg(created_by),
  sqlc.narg(fund_id), coalesce((select f.name from budget_funds f where f.id = sqlc.narg(fund_id)::uuid), ''));

-- name: InsertClosure :exec
insert into budget_closures (tenant_id, id, period_id, next_period_id, summary, created_by) values (app_tenant(), $1, $2, $3, $4, $5);

-- name: ClosePeriodRow :exec
update budget_periods set status = 'closed', closed_at = now(), closed_by = $2 where id = $1;

-- name: ClosureByID :one
select id, period_id, next_period_id, status,
  coalesce((summary->>'return_cents')::bigint, 0)::bigint as return_cents, coalesce((summary->>'carry_cents')::bigint, 0)::bigint as carry_cents,
  coalesce((summary->>'lapse_cents')::bigint, 0)::bigint as lapse_cents, created_at, undone_at
from budget_closures where id::text = $1;

-- name: ClosuresOfPeriod :many
-- Stesse colonne di ClosureByID.
select id, period_id, next_period_id, status,
  coalesce((summary->>'return_cents')::bigint, 0)::bigint as return_cents, coalesce((summary->>'carry_cents')::bigint, 0)::bigint as carry_cents,
  coalesce((summary->>'lapse_cents')::bigint, 0)::bigint as lapse_cents, created_at, undone_at
from budget_closures where period_id::text = $1 order by created_at;

-- name: LastConfirmedClosure :one
select id, next_period_id from budget_closures where period_id = $1 and status = 'confirmed' order by created_at desc limit 1;

-- name: CountAllocationMovements :one
select count(*) from budget_movements where period_id = $1 and kind in ('allocate','transfer','adjust') and closure_id is null;

-- name: PeriodStatus :one
select status from budget_periods where id = $1;

-- name: ClosureMovements :many
select period_id, allocation_id, kind, amount_cents, counterpart_id from budget_movements where closure_id = $1 order by created_at, id;

-- name: MarkClosureUndone :exec
update budget_closures set status = 'undone', undone_by = $2, undone_at = now() where id = $1;

-- name: ReopenPeriod :exec
update budget_periods set status = 'open', closed_at = null, closed_by = null where id = $1;
