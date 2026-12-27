-- name: EvSettings :one
select ev_enabled, ev_method, percent_complete, baseline_budget_id
from ext_project where element_id = $1;

-- name: EvBac :one
select coalesce(sum(l.amount_cents
		+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = l.id and t.status = 'approved'), 0)
		- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = l.id and t.status = 'approved'), 0)), 0)::bigint as bac
from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
where case when sqlc.narg(baseline)::uuid is not null then b.id = sqlc.narg(baseline)::uuid
           else b.element_id in (select w.id from finance_work(sqlc.arg(element_id)::uuid) w(id)) and b.status = 'approved' and b.kind <> 'forecast' end;

-- name: EvTasks :many
-- Le attività del lavoro: i work package del progetto; finché non ce ne sono, gli impatti stimati nella richiesta.
with work as (select w.id from finance_work(sqlc.arg(element_id)::uuid) w(id)),
packages as (
  select x.element_id, x.estimate_effort_days from ext_work_package x join work on work.id = x.project_id
), tasks as (
  select element_id, estimate_effort_days from packages
  union all
  select x.element_id, x.estimate_effort_days from delivery_impacts x join work on work.id = x.request_id
  where not exists (select 1 from packages)
)
select e.start_at, e.due_at, coalesce(t.estimate_effort_days, 0)::float8 as days, coalesce(o.category, 'todo')::text as category
from tasks t join elements e on e.id = t.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id;

-- name: ElementWindow :one
select start_at, due_at from elements where id = $1;

-- name: EvActualTo :one
select coalesce(sum(amount_base_cents), 0)::bigint as total from cost_rollups
where element_id in (select f.id from finance_work(sqlc.arg(element_id)::uuid) w(id), lateral finance_family(w.id) f) and kind = 'actual' and period <= sqlc.arg(period)::date;

-- name: SaveEvSnapshot :exec
insert into ev_snapshots (tenant_id, element_id, period_end, bac_cents, pv_cents, ev_cents, ac_cents, percent_complete, manual, computed_at)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, now())
on conflict (tenant_id, element_id, period_end) do update set bac_cents = excluded.bac_cents, pv_cents = excluded.pv_cents,
	ev_cents = excluded.ev_cents, ac_cents = excluded.ac_cents, percent_complete = excluded.percent_complete, manual = excluded.manual, computed_at = now();

-- name: EvSnapshots :many
select period_end, bac_cents, pv_cents, ev_cents, ac_cents, percent_complete, cpi, spi, manual, computed_at
from ev_snapshots where element_id = $1 order by period_end;

-- name: EvBaselineValid :one
select exists (select 1 from budgets where id::text = sqlc.arg(budget_id)::text and element_id in (select w.id from finance_work(sqlc.arg(element_id)::uuid) w(id)) and status in ('approved','superseded') and kind <> 'forecast')::boolean as ok;

-- name: SaveEvSettings :exec
insert into ext_project (tenant_id, element_id, ev_enabled, ev_method, baseline_budget_id, percent_complete, updated_by, updated_at)
values (app_tenant(), $1, $2, $3, $4, $5, $6, now())
on conflict (tenant_id, element_id) do update set ev_enabled = excluded.ev_enabled, ev_method = excluded.ev_method,
	baseline_budget_id = excluded.baseline_budget_id, percent_complete = excluded.percent_complete, updated_by = excluded.updated_by, updated_at = now();

-- name: EvEnabledProjects :many
select p.element_id::text from ext_project p join elements e on e.tenant_id = p.tenant_id and e.id = p.element_id
where p.ev_enabled and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.number limit 200;

-- name: EvProjectsByTenant :many
select tenant_id::text as tenant, array_agg(element_id::text)::text[] as elements from ext_project where ev_enabled group by tenant_id;

-- name: EvSnapshotIsManual :one
select coalesce((select manual from ev_snapshots where element_id = $1 and period_end = $2), false)::boolean as manual;
