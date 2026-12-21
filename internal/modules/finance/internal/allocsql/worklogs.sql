-- Il calcolo dei costi delle ore ha una parte comune (wl, pick, calc) scritta in entrambe le query
-- che la usano: sqlc non compone frammenti.
-- name: UpsertWorkLogCosts :many
with wl as (select w.* from work_logs w where (w.id::text = any(sqlc.arg(ids)::text[]) or w.member_id::text = any(sqlc.arg(member_ids)::text[]) or w.role_key = any(sqlc.arg(roles)::text[]) or sqlc.arg(all_logs)::boolean)),
pick as (
	select wl.id as work_log_id, wl.tenant_id, wl.element_id, wl.work_date, wl.minutes, wl.capitalizable,
	       coalesce(pr.id, rr.id) as rate_id, coalesce(pr.hourly_cents, rr.hourly_cents) as hourly, coalesce(pr.currency, rr.currency) as currency
	from wl
	left join lateral (select id, hourly_cents, currency from rates r where r.member_id = wl.member_id and r.provider_element_id is null
	                   and r.valid_from <= wl.work_date and (r.valid_to is null or r.valid_to >= wl.work_date)
	                   order by r.valid_from desc limit 1) pr on true
	left join lateral (select id, hourly_cents, currency from rates r where r.member_id is null and r.role_key = wl.role_key
	                   and r.provider_element_id is null and r.valid_from <= wl.work_date and (r.valid_to is null or r.valid_to >= wl.work_date)
	                   order by r.valid_from desc limit 1) rr on pr.id is null
),
calc as (
	select p.*, round(p.minutes * p.hourly / 60.0)::bigint as amount,
	       case when p.currency = sqlc.arg(base_currency)::text then 1::numeric else fx.rate_to_base end as fx
	from pick p
	left join lateral (select rate_to_base from exchange_rates x where x.currency = p.currency and x.valid_on <= p.work_date
	                   order by x.valid_on desc limit 1) fx on p.currency <> sqlc.arg(base_currency)::text
	where p.rate_id is not null
)
insert into cost_entries (tenant_id, id, element_id, cost_category_id, source, source_ref, work_log_id, entry_date, kind,
	amount_cents, currency, amount_base_cents, fx_rate, capitalizable, rate_id, description, created_by)
select c.tenant_id, gen_random_uuid(), c.element_id, sqlc.arg(labor_category_id)::uuid, 'work_log', c.work_log_id::text, c.work_log_id, c.work_date, 'actual',
       c.amount, c.currency, round(c.amount * c.fx)::bigint, c.fx, c.capitalizable, c.rate_id, 'Ore registrate', sqlc.narg(actor_id)::uuid
from calc c where c.fx is not null
on conflict (tenant_id, work_log_id) where work_log_id is not null do update set
	element_id = excluded.element_id, cost_category_id = excluded.cost_category_id, entry_date = excluded.entry_date,
	amount_cents = excluded.amount_cents, currency = excluded.currency, amount_base_cents = excluded.amount_base_cents,
	fx_rate = excluded.fx_rate, capitalizable = excluded.capitalizable, rate_id = excluded.rate_id, updated_at = now()
where (cost_entries.element_id, cost_entries.cost_category_id, cost_entries.entry_date, cost_entries.amount_cents, cost_entries.currency,
       cost_entries.amount_base_cents, cost_entries.capitalizable, cost_entries.rate_id)
      is distinct from (excluded.element_id, excluded.cost_category_id, excluded.entry_date, excluded.amount_cents, excluded.currency,
       excluded.amount_base_cents, excluded.capitalizable, excluded.rate_id)
returning element_id::text;

-- name: DeleteUncostedWorkLogs :exec
with wl as (select w.* from work_logs w where (w.id::text = any(sqlc.arg(ids)::text[]) or w.member_id::text = any(sqlc.arg(member_ids)::text[]) or w.role_key = any(sqlc.arg(roles)::text[]) or sqlc.arg(all_logs)::boolean)),
pick as (
	select wl.id as work_log_id, wl.tenant_id, wl.element_id, wl.work_date, wl.minutes, wl.capitalizable,
	       coalesce(pr.id, rr.id) as rate_id, coalesce(pr.hourly_cents, rr.hourly_cents) as hourly, coalesce(pr.currency, rr.currency) as currency
	from wl
	left join lateral (select id, hourly_cents, currency from rates r where r.member_id = wl.member_id and r.provider_element_id is null
	                   and r.valid_from <= wl.work_date and (r.valid_to is null or r.valid_to >= wl.work_date)
	                   order by r.valid_from desc limit 1) pr on true
	left join lateral (select id, hourly_cents, currency from rates r where r.member_id is null and r.role_key = wl.role_key
	                   and r.provider_element_id is null and r.valid_from <= wl.work_date and (r.valid_to is null or r.valid_to >= wl.work_date)
	                   order by r.valid_from desc limit 1) rr on pr.id is null
),
calc as (
	select p.*, round(p.minutes * p.hourly / 60.0)::bigint as amount,
	       case when p.currency = sqlc.arg(base_currency)::text then 1::numeric else fx.rate_to_base end as fx
	from pick p
	left join lateral (select rate_to_base from exchange_rates x where x.currency = p.currency and x.valid_on <= p.work_date
	                   order by x.valid_on desc limit 1) fx on p.currency <> sqlc.arg(base_currency)::text
	where p.rate_id is not null
)
delete from cost_entries ce using wl
where ce.work_log_id = wl.id and not exists (select 1 from calc c where c.work_log_id = wl.id and c.fx is not null);

-- name: WorkLogCostCounts :one
select count(c.id) as costed, (count(*) - count(c.id))::bigint as without_rate from work_logs w
left join cost_entries c on c.tenant_id = w.tenant_id and c.work_log_id = w.id
where (w.id::text = any(sqlc.arg(ids)::text[]) or w.member_id::text = any(sqlc.arg(member_ids)::text[]) or w.role_key = any(sqlc.arg(roles)::text[]) or sqlc.arg(all_logs)::boolean);

-- name: ListWorkLogs :many
select w.id::text as id, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then w.element_id::text else '' end::text as element_id, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.ref, '') else '' end::text as element_key, (not coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false))::boolean as restricted,
	w.member_id::text as member_id, m.display_name as member, w.work_date, w.minutes, w.role_key, w.capitalizable, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then w.text end as text, c.amount_base_cents,
	case when r.member_id is not null then 'member' when r.id is not null then 'role' end as rate_kind, r.hourly_cents, r.currency, c.fx_rate
from work_logs w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join members m on m.tenant_id = w.tenant_id and m.id = w.member_id
left join cost_entries c on c.tenant_id = w.tenant_id and c.work_log_id = w.id
left join rates r on r.tenant_id = c.tenant_id and r.id = c.rate_id
where (sqlc.narg(element_id)::uuid is null or w.element_id in (select id from finance_family(sqlc.narg(element_id)::uuid))) and (sqlc.arg(member_id)::text = '' or w.member_id::text = sqlc.arg(member_id)::text)
  and (sqlc.narg(from_date)::date is null or w.work_date >= sqlc.narg(from_date)::date) and (sqlc.narg(to_date)::date is null or w.work_date <= sqlc.narg(to_date)::date)
order by w.work_date desc, w.created_at desc limit 500;

-- name: AddWorkLog :exec
insert into work_logs (tenant_id, id, element_id, member_id, work_date, minutes, role_key, capitalizable, text, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: DeleteWorkLog :one
delete from work_logs where id::text = $1 returning element_id::text as element_id;

