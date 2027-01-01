-- Che cosa cambierebbe ricalcolando le ore adesso, con la stessa scelta di tariffa e cambio di UpsertWorkLogCosts.
-- Con without_rate si fa finta che quella tariffa non ci sia più.
-- name: RecostPreview :one
with wl as (select w.* from work_logs w where w.member_id = sqlc.narg(member_id)::uuid or w.role_key = sqlc.narg(role_key)::text or sqlc.arg(all_logs)::boolean),
pick as (
	select wl.id as work_log_id, wl.work_date, wl.minutes, coalesce(pr.id, rr.id) as rate_id, coalesce(pr.hourly_cents, rr.hourly_cents) as hourly, coalesce(pr.currency, rr.currency) as currency
	from wl
	left join lateral (select id, hourly_cents, currency from rates r where r.member_id = wl.member_id and r.provider_element_id is null and r.id is distinct from sqlc.narg(without_rate)::uuid
	                   and r.valid_from <= wl.work_date and (r.valid_to is null or r.valid_to >= wl.work_date)
	                   order by r.valid_from desc limit 1) pr on true
	left join lateral (select id, hourly_cents, currency from rates r where r.member_id is null and r.role_key = wl.role_key and r.id is distinct from sqlc.narg(without_rate)::uuid
	                   and r.provider_element_id is null and r.valid_from <= wl.work_date and (r.valid_to is null or r.valid_to >= wl.work_date)
	                   order by r.valid_from desc limit 1) rr on pr.id is null
),
after as (
	select p.work_log_id, round(round(p.minutes * p.hourly / 60.0) * case when p.currency = sqlc.arg(base_currency)::text then 1::numeric else fx.rate_to_base end)::bigint as cents
	from pick p
	left join lateral (select rate_to_base from exchange_rates x where x.currency = p.currency and x.valid_on <= p.work_date
	                   order by x.valid_on desc limit 1) fx on p.currency <> sqlc.arg(base_currency)::text
	where p.rate_id is not null
),
diff as (
	select wl.minutes, wl.work_date, ce.amount_base_cents as was, a.cents as becomes
	from wl left join cost_entries ce on ce.tenant_id = wl.tenant_id and ce.work_log_id = wl.id left join after a on a.work_log_id = wl.id
	where ce.amount_base_cents is distinct from a.cents
)
select coalesce(sum(d.minutes) filter (where d.becomes is not null), 0)::bigint as changed_minutes,
       coalesce(sum(d.minutes) filter (where d.becomes is null), 0)::bigint as uncosted_minutes,
       coalesce(sum(d.was), 0)::bigint as before_cents, coalesce(sum(d.becomes), 0)::bigint as after_cents,
       coalesce((select array_agg(distinct p.name) from budget_periods p where p.status = 'closed' and exists (select 1 from diff x where x.work_date between p.start_date and p.end_date)), '{}')::text[] as closed_periods
from diff d;
