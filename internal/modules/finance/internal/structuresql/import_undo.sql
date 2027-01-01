-- Che cosa toglie annullare un'importazione: le voci rimaste, il loro importo e i periodi di budget in cui cadono. Le ore
-- portano con sé il costo calcolato. Un giorno conta nel periodo chiuso, se ce n'è uno.
-- name: RunsToUndo :many
select r.id, count(*)::bigint as rows, coalesce(sum(x.cents), 0)::bigint as amount_cents, min(x.day)::date as first_day, max(x.day)::date as last_day,
       coalesce(array_agg(distinct p.name) filter (where p.status = 'closed'), '{}')::text[] as closed_periods
from import_runs r
join lateral (
  select c.entry_date as day, c.amount_base_cents as cents from cost_entries c where c.tenant_id = r.tenant_id and c.import_run_id = r.id
  union all
  select w.work_date, coalesce(ce.amount_base_cents, 0) from work_logs w left join cost_entries ce on ce.tenant_id = w.tenant_id and ce.work_log_id = w.id
  where w.tenant_id = r.tenant_id and w.import_run_id = r.id
) x on true
left join lateral (select b.name, b.status from budget_periods b where b.status = 'closed' and x.day between b.start_date and b.end_date order by b.start_date limit 1) p on true
where r.id = any(sqlc.arg(ids)::uuid[]) and r.status = 'done' and r.target in ('cost_entries', 'work_logs')
group by r.id;
