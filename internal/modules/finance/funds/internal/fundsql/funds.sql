-- name: Funds :many
-- I fondi con i loro numeri in un periodo. previous è il nodo dello stesso fondo nel periodo appena prima, se è ancora aperto:
-- quanto ne resta passa a questo periodo o torna alla finanza.
select f.id, f.name, f.owner_id, coalesce(m.display_name, '')::text as owner, f.body_id, coalesce(b.name, '')::text as body, f.propose_over_cents, f.archived,
  a.id as node_id, coalesce((select sum(v.amount_cents) from budget_movements v where v.allocation_id = a.id), 0)::bigint as amount_cents,
  coalesce(allocation_given_cents(a.id), 0)::bigint as given_cents,
  coalesce((select sum(p.amount_cents) from open_budget_promises p where p.fund_id = f.id and p.starts_on between cur.start_date and cur.end_date), 0)::bigint as promised_cents,
  coalesce(prev.id::text, '')::text as previous_node, coalesce(prev.name, '')::text as previous_period, coalesce(prev.end_policy, '')::text as previous_policy,
  coalesce(prev.left_cents, 0)::bigint as previous_left_cents
from budget_funds f cross join (select p.id, p.start_date, p.end_date from budget_periods p where p.id = sqlc.arg(period_id)) cur
left join budget_allocations a on a.tenant_id = f.tenant_id and a.fund_id = f.id and a.period_id = cur.id and not a.archived
left join members m on m.tenant_id = f.tenant_id and m.id = f.owner_id
left join governance_bodies b on b.tenant_id = f.tenant_id and b.id = f.body_id
left join lateral (
  select n.id, q.name, coalesce(n.end_policy, (select s.end_policy from finance_settings s), 'return') as end_policy,
    (select coalesce(sum(v.amount_cents), 0) from budget_movements v where v.allocation_id = n.id) - allocation_given_cents(n.id)
      - coalesce((select sum(p.amount_cents) from open_budget_promises p where p.fund_id = f.id and p.starts_on between q.start_date and q.end_date), 0) as left_cents
  from budget_allocations n join budget_periods q on q.tenant_id = n.tenant_id and q.id = n.period_id and q.status in ('open', 'closing')
  where n.tenant_id = f.tenant_id and n.fund_id = f.id and not n.archived and q.end_date = cur.start_date - 1
  limit 1
) prev on true
where not f.archived or a.id is not null
order by f.created_at, f.name;

-- name: Fund :one
select id, name, owner_id, body_id, propose_over_cents, archived from budget_funds where id::text = sqlc.arg(id)::text for update;

-- name: AddFund :one
insert into budget_funds (name, owner_id, body_id, propose_over_cents, created_by)
values (btrim(sqlc.arg(name)::text), sqlc.narg(owner_id), sqlc.narg(body_id), sqlc.narg(propose_over_cents), sqlc.narg(created_by)) returning id;

-- name: SaveFund :exec
update budget_funds set name = btrim(sqlc.arg(name)::text), owner_id = sqlc.narg(owner_id), body_id = sqlc.narg(body_id), propose_over_cents = sqlc.narg(propose_over_cents)
where id = sqlc.arg(id);

-- name: RenameFundNodes :exec
update budget_allocations set name = btrim(sqlc.arg(name)::text) where fund_id = sqlc.arg(fund_id)::uuid;

-- name: ArchiveFund :exec
update budget_funds set archived = true where id = $1;

-- name: OpenFundNodes :many
select a.id::text as id from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
where a.fund_id = $1 and not a.archived and p.status <> 'closed';

-- name: FundInUse :one
-- Un fondo con soldi promessi, o per cui si sta facendo una gara, non si toglie.
select (exists (select 1 from open_budget_promises p where p.fund_id = sqlc.arg(id)::uuid)
  or exists (select 1 from demand_campaigns c where c.fund_id = sqlc.arg(id)::uuid and c.status <> 'closed'))::boolean as in_use;

-- name: Bodies :many
select id::text as id, name from governance_bodies where not archived order by name;

-- name: MemberExists :one
select exists (select 1 from members where id::text = sqlc.arg(id)::text and status = 'active')::boolean;

-- name: BodyExists :one
select exists (select 1 from governance_bodies where id::text = sqlc.arg(id)::text and not archived)::boolean;

-- name: YearOfPeriod :one
select y.id::text as id, y.name, y.start_date, y.end_date from budget_periods p join fiscal_years y on y.tenant_id = p.tenant_id and y.id = p.fiscal_year_id where p.id = $1;

-- name: Year :one
select y.id::text as id, y.name, y.start_date, y.end_date from fiscal_years y where y.id::text = sqlc.arg(id)::text for update;

-- name: ReleasePeriods :many
select fiscal_year_id::text as year_id, starts_on, ends_on from budget_release_periods order by starts_on;

-- name: SuggestedPeriods :many
select starts_on::date as starts_on, ends_on::date as ends_on from suggested_release_periods(sqlc.arg(year_id)::uuid);

-- name: ClearReleasePeriods :exec
delete from budget_release_periods where fiscal_year_id = $1;

-- name: AddReleasePeriod :exec
insert into budget_release_periods (fiscal_year_id, starts_on, ends_on) values ($1, $2, $3);

-- name: ManualTranches :one
-- L'organizzazione sblocca i soldi dei progetti a mano: anche un anno senza periodi va sbloccato.
select coalesce((select budget_tranches from project_settings), false)::boolean;

-- Ciò che tiene in uso i fondi: soldi promessi, soldi e lavori nei periodi ancora aperti, una campagna in corso. Gli stessi
-- controlli di FundInUse e dell'archiviazione di un'area.
-- name: FundsHeld :many
select f.id::text as id,
  coalesce((select sum(p.amount_cents) from open_budget_promises p where p.fund_id = f.id), 0)::bigint as promised_cents,
  coalesce((select min(c.title) from demand_campaigns c where c.fund_id = f.id and c.status <> 'closed'), '')::text as campaign,
  coalesce((select sum(v.amount_cents) from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id and p.status <> 'closed'
            join budget_movements v on v.allocation_id = a.id where a.fund_id = f.id and not a.archived), 0)::bigint as money_cents,
  exists (select 1 from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id and p.status <> 'closed'
          join budgets b on b.allocation_id = a.id and b.status not in ('superseded', 'released') where a.fund_id = f.id and not a.archived)::boolean as used
from budget_funds f where not f.archived;
