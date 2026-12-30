-- name: PlafondOf :one
-- L'esercizio collegato alla graduatoria, altrimenti quello in corso, altrimenti il prossimo: chi programma l'anno nuovo
-- confronta le richieste prima che cominci.
select f.id::text as id, f.name, f.envelope_cents,
       coalesce((select sum(budget_line_effective(l.id, l.amount_cents)) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
                 where b.fiscal_year_id = f.id and b.status = 'approved' and b.kind <> 'forecast'), 0)::bigint as allocated_cents,
       coalesce(f.id = fs.portfolio_fiscal_year_id, false)::boolean as linked, coalesce(fs.portfolio_basis, 'residual')::text as basis
from fiscal_years f left join finance_settings fs on fs.tenant_id = f.tenant_id
where f.envelope_cents is not null and f.status <> 'closed'
  and (f.id = fs.portfolio_fiscal_year_id or f.end_date >= current_date)
order by coalesce(f.id = fs.portfolio_fiscal_year_id, false) desc, (f.start_date > current_date), abs(f.start_date - current_date) limit 1;

-- name: RequestUnitSponsors :many
select d.element_id::text as id, coalesce(u.name, '')::text as unit,
       coalesce((select string_agg(coalesce(m.display_name, g.name, ou.name), ', ' order by coalesce(m.display_name, g.name, ou.name))
                 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'sponsor'
                 left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
                 left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
                 left join org_units ou on ou.tenant_id = sh.tenant_id and ou.id = sh.holder_unit_id
                 where sh.element_id = d.element_id), '')::text as sponsor
from ext_demand d left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
where d.element_id = any(sqlc.arg(ids)::uuid[]);

-- name: RequestDependencies :many
select distinct coalesce(x.request_id,r.source_id)::text as source,coalesce(y.request_id,r.target_id)::text as target
 from relations r join relation_types rt on rt.id=r.type_id and rt.tenant_id=r.tenant_id and rt.key='depends_on'
 left join delivery_impacts x on x.tenant_id=r.tenant_id and x.element_id=r.source_id
 left join delivery_impacts y on y.tenant_id=r.tenant_id and y.element_id=r.target_id
 join elements a on a.tenant_id=r.tenant_id and a.id=r.source_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
 join elements b on b.tenant_id=r.tenant_id and b.id=r.target_id and b.deleted_at is null and (b.confidential_root_id is null or conf_viewer_ok(b.confidential_root_id))
 where coalesce(x.request_id,r.source_id)=any(sqlc.arg(ids)::uuid[]) and coalesce(y.request_id,r.target_id)=any(sqlc.arg(ids)::uuid[]);

-- name: PlannedReleaseDates :many
select c.request_element_id::text as request_id,min(p.planned_for)::text as day from changes c join release_plans p on p.change_id=c.id and p.tenant_id=c.tenant_id where c.request_element_id=any(sqlc.arg(ids)::uuid[]) and p.status='planned' and p.planned_for is not null group by 1;

-- name: FirstProductionDays :many
select request_id::text as request_id,first_day::text as day from first_production where request_id=any(sqlc.arg(ids)::uuid[]);

-- name: MeetingReviews :many
select r.request_id::text as request_id, rt.name as type, r.stage, r.outcome_label, r.outcome_polarity
from ext_review r join review_types rt on rt.tenant_id = r.tenant_id and rt.id = r.review_type_id
where r.request_id = any(sqlc.arg(ids)::uuid[]) and r.stage <> 'cancelled' and r.superseded_by is null order by rt.name;

-- name: MeetingRequirements :many
select request_id::text as request_id, count(*)::int as total, (count(*) filter (where stage = 'verified'))::int as verified
from ext_requirement where request_id = any(sqlc.arg(ids)::uuid[]) and stage not in ('waived', 'not_applicable') group by request_id;

-- name: PageRefByTitle :one
select e.ref::text from elements e
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = sqlc.arg(page_type)
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and sp.key = sqlc.arg(space_key) and e.title = sqlc.arg(title) limit 1;

-- name: UnitName :one
select name from org_units where id::text = sqlc.arg(id)::text;

-- name: AllocationOf :one
select id::text from budget_allocations where period_id::text = sqlc.arg(period_id)::text and org_unit_id::text = sqlc.arg(unit_id)::text and not archived limit 1;

-- name: AreaPeriods :many
-- I periodi già assegnati in cui almeno un'area ha un budget. Il primo per preference è quello da proporre: nell'esercizio
-- che alimenta il portafoglio, altrimenti quello in corso, altrimenti il più recente ancora aperto.
select p.id::text as id, p.name, f.name as fiscal_year,
       row_number() over (order by coalesce(f.id = fs.portfolio_fiscal_year_id, false) desc, (current_date between p.start_date and p.end_date) desc,
                                   (p.status <> 'closed') desc, p.start_date desc) as preference
from budget_periods p join fiscal_years f on f.tenant_id = p.tenant_id and f.id = p.fiscal_year_id
left join finance_settings fs on fs.tenant_id = p.tenant_id
where p.status <> 'planning'
  and exists (select 1 from budget_allocations a where a.tenant_id = p.tenant_id and a.period_id = p.id and a.org_unit_id is not null and not a.archived)
order by p.start_date, p.name;
