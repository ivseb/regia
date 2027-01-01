-- I periodi di sblocco decisi dalla finanza valgono come il budget a tranche acceso: i soldi arrivano a rate.
-- name: TrancheSetting :one
select case when exists (select 1 from budget_release_periods) then true else (select budget_tranches from project_settings) end as budget_tranches;

-- name: ReleaseCalendar :one
select exists (select 1 from budget_release_periods)::boolean;

-- name: SetTrancheSetting :exec
insert into project_settings (tenant_id, budget_tranches, updated_by) values (app_tenant(), $1, $2)
on conflict (tenant_id) do update set budget_tranches = excluded.budget_tranches, updated_by = excluded.updated_by, updated_at = now();

-- name: Unlocked :many
select p::text as project_id, project_unlocked_cents(p)::bigint as amount_cents from unnest(@project_ids::uuid[]) p;

-- name: CurrentBudget :one
select budget_cents from ext_work_package where element_id = $1;

-- name: Assigned :one
select coalesce(sum(w.budget_cents), 0)::bigint from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where w.project_id = $1 and coalesce(o.category, '') <> 'cancelled';

-- name: Spent :one
select coalesce(sum(r.amount_base_cents), 0)::bigint from cost_rollups r where r.kind = 'actual' and r.element_id in (
  select f.id from (select sqlc.arg(project_id)::uuid as id
    union select q.request_id from project_requests q where q.project_id = sqlc.arg(project_id)::uuid and q.carries_request_scope) w
  cross join lateral finance_family(w.id) f(id));

-- name: Tranches :many
select t.id::text, t.amount_cents, t.note, m.display_name, t.created_at
from project_budget_tranches t
left join members m on m.tenant_id = t.tenant_id and m.id = t.created_by
where t.project_id = $1 order by t.created_at desc, t.id;

-- name: LockTranches :exec
select pg_advisory_xact_lock(hashtextextended($1, 31));

-- name: UnlockTranche :one
insert into project_budget_tranches (tenant_id, project_id, amount_cents, note, created_by)
values (app_tenant(), $1, $2, $3, $4) returning id::text;
