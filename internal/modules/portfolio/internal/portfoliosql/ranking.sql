-- name: PortfolioSettings :one
select p.mandatory_first, p.budget_cents, p.estimate_basis, p.excluded_phases, p.rank_roles, p.updated_at, m.display_name
from portfolio_settings p left join members m on m.tenant_id = p.tenant_id and m.id = p.updated_by;

-- name: ObjectRoleExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes));

-- name: UpsertPortfolioSettings :exec
insert into portfolio_settings (tenant_id, mandatory_first, budget_cents, estimate_basis, excluded_phases, rank_roles, updated_by, updated_at)
values (app_tenant(), sqlc.arg(mandatory_first)::boolean, sqlc.narg(budget_cents)::bigint, sqlc.arg(estimate_basis)::text,
	sqlc.arg(excluded_phases)::text[], sqlc.arg(rank_roles)::text[], sqlc.narg(updated_by)::uuid, now())
on conflict (tenant_id) do update set mandatory_first = excluded.mandatory_first, budget_cents = excluded.budget_cents,
	estimate_basis = excluded.estimate_basis, excluded_phases = excluded.excluded_phases, rank_roles = excluded.rank_roles,
	updated_by = excluded.updated_by, updated_at = now();

-- name: FinanceBudgetSource :one
select f.name, s.portfolio_basis from finance_settings s
join fiscal_years f on f.tenant_id = s.tenant_id and f.id = s.portfolio_fiscal_year_id;

-- name: SuggestedFiscalYear :one
select id::text as id, name, envelope_cents::bigint as envelope_cents from fiscal_years
where end_date >= current_date and envelope_cents is not null and status <> 'closed'
order by (start_date > current_date), abs(start_date - current_date) limit 1;

-- name: CurrentRequestScorecard :one
select s.key, s.name, s.version from scorecards s join element_types t on t.tenant_id = s.tenant_id and t.id = s.type_id
where s.status = 'published' and t.key = 'business_request' order by s.key limit 1;

-- name: RankingItems :many
select e.id::text as id, coalesce(e.ref, '')::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       d.is_mandatory, d.driver, d.regulatory_deadline, d.desired_date, d.estimate_low_cents, d.estimate_high_cents,
       d.score, sc.version as score_version, coalesce(sc.status <> 'published', false)::boolean as score_stale,
       coalesce(d.rank, 0)::int as pin, d.rank_reason, rm.display_name as pinned_by, d.rank_set_at, e.created_at
from ext_demand d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join scorecards sc on sc.tenant_id = d.tenant_id and sc.id = d.score_scorecard_id
left join members rm on rm.tenant_id = d.tenant_id and rm.id = d.rank_set_by
where d.merged_into_element_id is null
  and coalesce(o.category, 'todo') in ('todo', 'in_progress')
  and not (coalesce(o.name, '') = any(sqlc.arg(excluded_phases)::text[]))
  and (sqlc.arg(unit_id)::text = '' or d.requesting_unit_id in (select org_subtree(sqlc.arg(unit_id)::text::uuid)))
  and (sqlc.arg(period_id)::text = '' or d.budget_period_id is null or d.budget_period_id = sqlc.arg(period_id)::text::uuid)
order by (case when sqlc.arg(mandatory_first)::boolean then not d.is_mandatory else false end), d.score desc nulls last,
         d.regulatory_deadline nulls last, e.created_at, e.id
limit sqlc.arg(row_limit)::bigint;

-- name: ApprovedBudgetElementsByAllocation :many
-- Il residuo di un nodo è già al netto dei budget approvati sui nodi che ha sotto: una divisione li conta come i suoi.
with recursive node(id) as (
	select a.id from budget_allocations a where a.id::text = sqlc.arg(allocation_id)::text
	union select c.id from budget_allocations c join node n on c.parent_id = n.id)
select distinct b.element_id::text as element_id from budgets b join node on node.id = b.allocation_id
where b.status = 'approved' and b.kind <> 'forecast';

-- name: ApprovedBudgetElementsByFiscalYear :many
select distinct b.element_id::text as element_id from budgets b
where b.fiscal_year_id::text = sqlc.arg(fiscal_year_id)::text and b.status = 'approved' and b.kind <> 'forecast';

-- name: ApprovedBudgetElementsByPortfolioYear :many
select distinct b.element_id::text as element_id from budgets b
where b.fiscal_year_id = (select portfolio_fiscal_year_id from finance_settings) and b.status = 'approved' and b.kind <> 'forecast';

-- name: MovableElements :many
select distinct sh.element_id::text as element_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = any(sqlc.arg(element_ids)::text[]::uuid[]) and r.key = any(sqlc.arg(role_keys)::text[])
  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(viewer)::text::uuid);

-- name: SetRank :exec
update ext_demand set rank = sqlc.narg(rank)::int, rank_reason = sqlc.arg(reason)::text, rank_set_by = sqlc.narg(set_by)::uuid, rank_set_at = clock_timestamp()
where element_id = sqlc.arg(element_id)::uuid;

-- name: ShiftRanks :exec
update ext_demand d set rank = (sqlc.arg(ranks)::int[])[o.ord]
from unnest(sqlc.arg(element_ids)::text[]::uuid[]) with ordinality o(id, ord) where d.element_id = o.id;

-- name: RemapExcludedPhases :exec
update portfolio_settings s set excluded_phases = (select array_agg(coalesce(sqlc.arg(phases)::jsonb ->> lower(p), p) order by n)
	from unnest(s.excluded_phases) with ordinality u(p, n))
where exists (select 1 from unnest(s.excluded_phases) p where sqlc.arg(phases)::jsonb ? lower(p));
