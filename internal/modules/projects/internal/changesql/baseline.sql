-- name: NextNumber :one
select coalesce(max(number), 0) + 1 as number from plan_baselines where project_id = $1;

-- name: CreateBaseline :one
insert into plan_baselines (tenant_id, project_id, number, note, change_request_id, start_date, end_date,
    currency, approved_cents, forecast_cents, created_by)
    values (app_tenant(), @project_id, @number, @note, sqlc.narg(change_request_id),
      sqlc.narg(start_date)::text::date, sqlc.narg(end_date)::text::date, sqlc.narg(currency),
      sqlc.narg(approved_cents), sqlc.narg(forecast_cents), sqlc.narg(created_by)) returning id::text;

-- name: AddBaselineItem :exec
insert into plan_baseline_items (tenant_id, baseline_id, item_id, kind, key, title, phase_id, phase_name,
    start_date, end_date, estimate_effort_days)
    select app_tenant(), @baseline_id::uuid, @item_id::uuid, @kind::text, @key::text, @title::text,
      sqlc.narg(phase_id)::uuid, sqlc.narg(phase_name)::text,
      sqlc.narg(start_date)::text::date, sqlc.narg(end_date)::text::date, sqlc.narg(effort_days)::float8
    where exists (select 1 from elements where id = @item_id::uuid);

-- name: UpdateMilestones :exec
update ext_milestone m set baseline_date = bi.end_date from plan_baseline_items bi
    where bi.baseline_id = $1 and bi.item_id = m.element_id and m.project_id = $2;

-- name: CurrentBaselines :many
select distinct on (b.project_id) b.project_id, b.id, b.number,
    coalesce(b.start_date::timestamptz, null) as start_date, coalesce(b.end_date::timestamptz, null) as end_date,
    to_char(b.created_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') as created_at, m.display_name, b.currency, b.approved_cents, b.forecast_cents
    from plan_baselines b left join members m on m.tenant_id = b.tenant_id and m.id = b.created_by
    where b.project_id = any(sqlc.arg(project_ids)::uuid[]) order by b.project_id, b.number desc;

-- name: BaselineDates :many
select baseline_id, item_id, coalesce(start_date::timestamptz, null) as start_date, coalesce(end_date::timestamptz, null) as end_date, kind, key, title
    from plan_baseline_items where baseline_id = any(sqlc.arg(baseline_ids)::uuid[]) order by end_date nulls last, key;

-- name: LockProject :exec
select 1 from elements where id = $1 for update;

-- name: LastNumber :one
select coalesce(max(number), 0)::int as number from plan_baselines where project_id = $1;

-- name: Baselines :many
select id::text from plan_baselines where project_id = $1 order by number desc;

-- name: BaselineProject :one
select project_id::text from plan_baselines where id::text = @baseline_id::text;

-- name: IsCurrent :one
select not exists (select 1 from plan_baselines where project_id = $1 and number > $2);

-- name: GetBaseline :one
select b.id, b.number, b.note,
    coalesce(b.start_date::timestamptz, null) as start_date, coalesce(b.end_date::timestamptz, null) as end_date,
    to_char(b.created_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') as created_at, m.display_name, b.currency, b.approved_cents, b.forecast_cents,
    b.from_budget, b.change_request_id, c.ref, c.title
    from plan_baselines b
    left join members m on m.tenant_id = b.tenant_id and m.id = b.created_by
    left join elements c on (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id)) and c.tenant_id = b.tenant_id and c.id = b.change_request_id
    left join spaces cs on cs.tenant_id = c.tenant_id and cs.id = c.space_id
    where b.id::text = @baseline_id::text and b.project_id = @project_id;

-- name: BaselineItems :many
select item_id, kind, key, title, phase_id, phase_name,
    coalesce(start_date::timestamptz, null) as start_date, coalesce(end_date::timestamptz, null) as end_date,
    estimate_effort_days from plan_baseline_items where baseline_id = $1 order by start_date nulls last, key;

-- name: ProjectPrograms :many
select element_id::text as project_id, program_id::text as program_id from ext_project where element_id = any(@project_ids::uuid[]) and program_id is not null;

-- name: BudgetRequests :many
-- Le richieste di cui il progetto porta il budget.
select project_id::text as project_id, request_id::text as request_id from project_requests where project_id = any(@project_ids::uuid[]) and carries_request_scope;

-- name: CopyBaseline :one
insert into plan_baselines (tenant_id, project_id, number, start_date, end_date, currency, approved_cents, forecast_cents, created_by, from_budget)
select b.tenant_id, b.project_id, (select max(x.number) + 1 from plan_baselines x where x.project_id = b.project_id), b.start_date, b.end_date,
    b.currency, sqlc.arg(approved_cents)::bigint, b.forecast_cents, sqlc.narg(created_by), true
from plan_baselines b where b.id = sqlc.arg(baseline_id) returning id::text, number;

-- name: CopyBaselineItems :exec
insert into plan_baseline_items (tenant_id, baseline_id, item_id, kind, key, title, phase_id, phase_name, start_date, end_date, estimate_effort_days)
select i.tenant_id, sqlc.arg(new_id)::uuid, i.item_id, i.kind, i.key, i.title, i.phase_id, i.phase_name, i.start_date, i.end_date, i.estimate_effort_days
from plan_baseline_items i where i.baseline_id = sqlc.arg(baseline_id);

-- name: BudgetDecidedWithChange :one
-- Il budget appena approvato nasce da una variazione del progetto: la baseline nuova la scrive lei, con il suo piano.
select exists (select 1 from budget_asks a join budgets b on b.tenant_id = a.tenant_id and b.id = a.budget_id
    where a.project_id = $1 and a.origin = 'change' and a.status in ('to_send', 'submitted') and b.status = 'approved');
