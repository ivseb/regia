-- name: ProjectYears :many
-- I soldi di un progetto anno per anno: assegnati con un budget approvato, promessi per gli anni dopo, spesi.
with work as (
  select sqlc.arg(project_id)::uuid as id
  union select r.request_id from project_requests r where r.project_id = sqlc.arg(project_id)::uuid and r.carries_request_scope
), money as (
  -- Le rate coprono l'intero anno. Solo un fondo che lo paga da solo può delegarne lo sblocco.
  select b.fiscal_year_id as year_id, sum(budget_line_effective(l.id, l.amount_cents)) as assigned, 0::numeric as promised,
    case when count(bp.fund_id) = count(*) and count(distinct bp.fund_id) = 1 then min(f.owner_id::text) end as owner_id
  from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
  left join lateral budget_payer(b.allocation_id) bp on true
  left join budget_funds f on f.id = bp.fund_id
  where b.element_id in (select id from work) and b.status = 'approved' and b.kind <> 'forecast' group by b.fiscal_year_id
  union all
  select f.id, 0, sum(p.amount_cents), null::text from open_budget_promises p join fiscal_years f on p.starts_on between f.start_date and f.end_date
  where p.element_id in (select id from work) group by f.id
), later as (
  select p.starts_on, sum(p.amount_cents) as promised from open_budget_promises p
  where p.element_id in (select id from work) and not exists (select 1 from fiscal_years f where p.starts_on between f.start_date and f.end_date)
  group by p.starts_on
)
select coalesce(f.id::text, '')::text as year_id, f.name::text as name, f.start_date::date as start_date, f.end_date::date as end_date,
  coalesce(max(m.owner_id), '')::text as owner_id, sum(m.assigned)::bigint as assigned_cents, sum(m.promised)::bigint as promised_cents,
  coalesce((select sum(r.amount_base_cents) from cost_rollups r where r.kind = 'actual' and r.period between date_trunc('month', f.start_date)::date and f.end_date
    and r.element_id in (select x.id from work w cross join lateral finance_family(w.id) x(id))), 0)::bigint as spent_cents
from money m join fiscal_years f on f.id = m.year_id group by f.id, f.name, f.start_date, f.end_date
union all
select '', to_char(l.starts_on, 'YYYY'), l.starts_on, (l.starts_on + interval '1 year' - interval '1 day')::date, '', 0, l.promised::bigint, 0 from later l
order by 3;

-- name: ProjectMoney :one
-- Chi paga e quanto era stato chiesto: la proposta fatta nella gara o l'importo presentato, il più alto dei due.
with work as (
  select sqlc.arg(project_id)::uuid as id
  union select r.request_id from project_requests r where r.project_id = sqlc.arg(project_id)::uuid and r.carries_request_scope
), paid as (
  select b.id, b.element_id, b.allocation_id, b.presented_cents,
    coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
      + coalesce((select sum(y.amount_cents) from budget_lines l join budget_line_years y on y.tenant_id = l.tenant_id and y.line_id = l.id where l.budget_id = b.id), 0) as total,
    (select p.budget_id from budget_promises p where p.new_budget_id = b.id limit 1) as promised_by
  from budgets b where b.element_id in (select id from work) and b.status = 'approved' and b.kind <> 'forecast'
), asked as (
  select p.id, greatest(coalesce(p.presented_cents, p.total), coalesce((select max(c.asked_cents + c.later_asked_cents) from demand_campaign_proposals c where c.element_id = p.element_id), 0)) as cents
  from paid p where p.promised_by is null
)
select coalesce((select array_agg(distinct bp.name order by bp.name) from paid p cross join lateral budget_payer(p.allocation_id) bp where coalesce(bp.name, '') <> ''), '{}')::text[] as payers,
  coalesce((select array_agg(distinct bp.fund_id::text) from paid p cross join lateral budget_payer(p.allocation_id) bp where bp.fund_id is not null), '{}')::text[] as funds,
  coalesce((select sum(cents) from asked), 0)::bigint as asked_cents,
  coalesce((select c.note from demand_campaign_proposals c where c.element_id in (select id from work) and c.note <> '' order by c.updated_at desc limit 1), '')::text as left_out,
  coalesce((select g.name from paid p cross join lateral budget_payer(p.allocation_id) bp join budget_funds f on f.id = bp.fund_id
    join governance_bodies g on g.tenant_id = f.tenant_id and g.id = f.body_id limit 1), '')::text as decided_by;

-- name: OwnsFund :one
select exists (select 1 from budget_funds where id::text = any(sqlc.arg(ids)::text[]) and owner_id::text = sqlc.arg(member_id)::text)::boolean;

-- name: Installments :many
select i.fiscal_year_id::text as year_id, i.position, i.due_on, i.ends_on, i.amount_cents, i.tranche_id, t.created_at as released_at, coalesce(m.display_name, '')::text as released_by
from project_installments i left join project_budget_tranches t on t.tenant_id = i.tenant_id and t.id = i.tranche_id
left join members m on m.tenant_id = t.tenant_id and m.id = t.created_by
where i.project_id = $1 order by i.fiscal_year_id, i.position;

-- name: LooseTranches :one
-- Soldi sbloccati prima che ci fossero le rate.
select coalesce(sum(t.amount_cents), 0)::bigint as cents from project_budget_tranches t
where t.project_id = $1 and not exists (select 1 from project_installments i where i.tenant_id = t.tenant_id and i.tranche_id = t.id);

-- name: DropPlanned :exec
delete from project_installments where project_id = $1 and fiscal_year_id = $2 and tranche_id is null;

-- name: AddInstallment :exec
insert into project_installments (project_id, fiscal_year_id, position, due_on, ends_on, amount_cents) values ($1, $2, $3, $4, $5, $6);

-- name: MarkReleased :exec
update project_installments set tranche_id = sqlc.arg(tranche_id)::uuid where project_id = $1 and fiscal_year_id = $2 and position = $3;

-- name: LockProjectMoney :exec
select pg_advisory_xact_lock(hashtextextended('tranche/' || sqlc.arg(project_id)::text, 31));

-- name: AddTranche :one
insert into project_budget_tranches (tenant_id, project_id, amount_cents, note, created_by)
values (app_tenant(), $1, $2, $3, $4) returning id::text;
