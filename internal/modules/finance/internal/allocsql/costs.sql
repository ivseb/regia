-- Il filtro delle voci è scritto per intero in entrambe le query: sqlc non compone frammenti.
-- name: CostTotals :one
select count(*) as total, coalesce(sum(cost_entry_weight(kind, amount_base_cents, invoiced_base_cents, order_closed)), 0)::bigint as total_base,
	coalesce(sum(amount_base_cents) filter (where kind = 'actual'), 0)::bigint as actual,
	coalesce(sum(cost_entry_weight(kind, amount_base_cents, invoiced_base_cents, order_closed)) filter (where kind = 'committed'), 0)::bigint as committed
from cost_entries c where (sqlc.narg(element_id)::uuid is null or c.element_id in (select id from finance_family(sqlc.narg(element_id)::uuid)))
	and (sqlc.arg(category_id)::text = '' or c.cost_category_id::text = sqlc.arg(category_id)::text) and (sqlc.arg(kind)::text = '' or c.kind = sqlc.arg(kind)::text) and (sqlc.arg(source)::text = '' or c.source = sqlc.arg(source)::text)
	and (sqlc.narg(from_date)::date is null or c.entry_date >= sqlc.narg(from_date)::date) and (sqlc.narg(to_date)::date is null or c.entry_date <= sqlc.narg(to_date)::date)
	and (sqlc.arg(search)::text = '' or (c.description ilike '%' || sqlc.arg(search)::text || '%' and exists (select 1 from elements ce where ce.tenant_id = c.tenant_id and ce.id = c.element_id and (ce.confidential_root_id is null or conf_viewer_ok(ce.confidential_root_id) or conf_shared_ok(ce.shared_read, conf_viewer()))))
		or c.supplier ilike '%' || sqlc.arg(search)::text || '%' or c.source_ref ilike '%' || sqlc.arg(search)::text || '%')
	and (sqlc.arg(entry_id)::text = '' or c.id::text = sqlc.arg(entry_id)::text)
	and (sqlc.arg(view)::text = '' or (sqlc.arg(view)::text = 'open_orders' and c.kind = 'committed' and cost_entry_weight(c.kind, c.amount_base_cents, c.invoiced_base_cents, c.order_closed) <> 0)
		or (sqlc.arg(view)::text = 'no_order' and c.kind = 'actual' and c.order_id is null))
	and (sqlc.narg(order_ids)::uuid[] is null or c.order_id = any (sqlc.narg(order_ids)::uuid[]));

-- name: CostList :many
select c.id::text as id, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then c.element_id::text else '' end::text as element_id, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then coalesce(e.ref, '') else '' end::text as element_key, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then e.title else '' end::text as element_title,
	(not coalesce((e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())), false))::boolean as restricted, c.cost_category_id::text as cost_category_id, cc.name as category, cc.nature, u.name as org_unit,
	c.source, c.source_ref, c.entry_date, c.kind, c.amount_cents, c.currency, c.amount_base_cents, c.fx_rate::float8 as fx_rate,
	c.capitalizable, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then c.description else '' end::text as description, c.supplier, m.display_name as member, w.minutes as minutes, r.hourly_cents,
	c.import_run_id, c.created_at, c.order_id, c.order_closed, c.invoiced_base_cents,
	cost_entry_weight(c.kind, c.amount_base_cents, c.invoiced_base_cents, c.order_closed) as open_base_cents, o.source_ref as order_ref, o.supplier as order_supplier
from cost_entries c
join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join cost_categories cc on cc.tenant_id = c.tenant_id and cc.id = c.cost_category_id
left join org_units u on u.tenant_id = c.tenant_id and u.id = c.org_unit_id
left join work_logs w on w.tenant_id = c.tenant_id and w.id = c.work_log_id
left join members m on m.tenant_id = w.tenant_id and m.id = w.member_id
left join rates r on r.tenant_id = c.tenant_id and r.id = c.rate_id
left join cost_entries o on o.tenant_id = c.tenant_id and o.id = c.order_id
where (sqlc.narg(element_id)::uuid is null or c.element_id in (select id from finance_family(sqlc.narg(element_id)::uuid)))
	and (sqlc.arg(category_id)::text = '' or c.cost_category_id::text = sqlc.arg(category_id)::text) and (sqlc.arg(kind)::text = '' or c.kind = sqlc.arg(kind)::text) and (sqlc.arg(source)::text = '' or c.source = sqlc.arg(source)::text)
	and (sqlc.narg(from_date)::date is null or c.entry_date >= sqlc.narg(from_date)::date) and (sqlc.narg(to_date)::date is null or c.entry_date <= sqlc.narg(to_date)::date)
	and (sqlc.arg(search)::text = '' or (c.description ilike '%' || sqlc.arg(search)::text || '%' and exists (select 1 from elements ce where ce.tenant_id = c.tenant_id and ce.id = c.element_id and (ce.confidential_root_id is null or conf_viewer_ok(ce.confidential_root_id) or conf_shared_ok(ce.shared_read, conf_viewer()))))
		or c.supplier ilike '%' || sqlc.arg(search)::text || '%' or c.source_ref ilike '%' || sqlc.arg(search)::text || '%')
	and (sqlc.arg(entry_id)::text = '' or c.id::text = sqlc.arg(entry_id)::text)
	and (sqlc.arg(view)::text = '' or (sqlc.arg(view)::text = 'open_orders' and c.kind = 'committed' and cost_entry_weight(c.kind, c.amount_base_cents, c.invoiced_base_cents, c.order_closed) <> 0)
		or (sqlc.arg(view)::text = 'no_order' and c.kind = 'actual' and c.order_id is null))
	and (sqlc.narg(order_ids)::uuid[] is null or c.order_id = any (sqlc.narg(order_ids)::uuid[])) and (sqlc.narg(cursor_date)::date is null or (c.entry_date, c.id) < (sqlc.narg(cursor_date)::date, sqlc.narg(cursor_id)::uuid))
order by c.entry_date desc, c.id desc limit sqlc.arg(row_limit)::bigint;

-- name: AddCostEntry :exec
insert into cost_entries (tenant_id, id, element_id, cost_category_id, org_unit_id, source, source_ref, entry_date, kind,
	amount_cents, currency, amount_base_cents, fx_rate, capitalizable, description, supplier, created_by, order_id)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, sqlc.arg(fx_rate)::text::numeric, $13, $14, $15, $16, $17);

-- L'ordine che una fattura salda: bloccato, perché due fatture insieme ne leggano lo stesso residuo.
-- name: OrderForInvoice :one
select id, element_id, cost_category_id, org_unit_id, supplier, capitalizable, amount_base_cents, invoiced_base_cents, order_closed
from cost_entries where id::text = $1 and kind = 'committed' for update;

-- name: CostForUpdate :one
select id, element_id, source, kind, entry_date, order_id, (work_log_id is not null)::boolean as from_hours
from cost_entries where id::text = $1 for update;

-- Dopo il blocco sull'ordine, una nuova lettura comprende anche le fatture confermate mentre si aspettava il blocco.
-- name: OrderHasInvoices :one
select exists (select 1 from cost_entries where order_id = sqlc.arg(order_id)::uuid)::boolean;

-- name: UpdateCostEntry :exec
update cost_entries set element_id = sqlc.arg(element_id), cost_category_id = sqlc.arg(cost_category_id), org_unit_id = sqlc.narg(org_unit_id),
	source_ref = sqlc.narg(source_ref), entry_date = sqlc.arg(entry_date), amount_cents = sqlc.arg(amount_cents), currency = sqlc.arg(currency),
	amount_base_cents = sqlc.arg(amount_base_cents), fx_rate = sqlc.arg(fx_rate)::text::numeric, capitalizable = sqlc.arg(capitalizable),
	description = sqlc.arg(description), supplier = sqlc.narg(supplier), order_id = sqlc.narg(order_id), updated_at = now()
where id = sqlc.arg(id);

-- name: SetOrderClosed :execrows
update cost_entries set order_closed = sqlc.arg(closed), updated_at = now() where id::text = sqlc.arg(id)::text and kind = 'committed';

-- name: DeleteManualCost :one
delete from cost_entries where id::text = $1 and source <> 'work_log' returning source, element_id::text as element_id, amount_base_cents, entry_date;

-- name: ClosedPeriodOn :one
select name from budget_periods where status = 'closed' and start_date <= $1 and end_date >= $1 order by start_date limit 1;
