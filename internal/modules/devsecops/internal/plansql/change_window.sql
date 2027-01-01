-- name: ChangeScheduleFields :one
select coalesce(o.name, e.fields->>sqlc.arg(class_key)::text, '') as class_name,
  coalesce(e.fields->>sqlc.arg(start_key)::text, '')::text as window_start, coalesce(e.fields->>sqlc.arg(end_key)::text, '')::text as window_end,
  coalesce(e.fields->>sqlc.arg(model_key)::text, '')::text as model
from elements e left join options o on o.tenant_id = e.tenant_id and o.id::text = e.fields->>sqlc.arg(class_key)::text
where e.id = sqlc.arg(element_id);

-- name: ListBlackouts :many
select id, to_char(date_from, 'YYYY-MM-DD') as date_from, to_char(date_to, 'YYYY-MM-DD') as date_to, label, environments, created_at
from change_blackouts
where (sqlc.arg(from_day)::text = '' or date_to >= nullif(sqlc.arg(from_day)::text, '')::date) and (sqlc.arg(to_day)::text = '' or date_from <= nullif(sqlc.arg(to_day)::text, '')::date)
order by date_from, date_to, created_at;

-- name: InsertBlackout :one
insert into change_blackouts (tenant_id, date_from, date_to, label, environments, created_by)
values (app_tenant(), sqlc.arg(from_day)::text::date, sqlc.arg(to_day)::text::date, sqlc.arg(label), sqlc.arg(environments)::text[], sqlc.narg(created_by))
returning id, to_char(date_from, 'YYYY-MM-DD') as date_from, to_char(date_to, 'YYYY-MM-DD') as date_to, label, environments, created_at;

-- name: UpdateBlackout :one
update change_blackouts set date_from = sqlc.arg(from_day)::text::date, date_to = sqlc.arg(to_day)::text::date, label = sqlc.arg(label), environments = sqlc.arg(environments)::text[]
where id = sqlc.arg(id)
returning id, to_char(date_from, 'YYYY-MM-DD') as date_from, to_char(date_to, 'YYYY-MM-DD') as date_to, label, environments, created_at;

-- name: DeleteBlackout :one
delete from change_blackouts where id = $1
returning to_char(date_from, 'YYYY-MM-DD') as date_from, to_char(date_to, 'YYYY-MM-DD') as date_to, label, environments;

-- name: SharedBlackouts :many
select to_char(date_from, 'YYYY-MM-DD') as date_from, to_char(date_to, 'YYYY-MM-DD') as date_to, label from change_blackouts
where date_from <= sqlc.arg(day)::text::date and date_to >= sqlc.arg(day)::text::date and (cardinality(environments) = 0 or sqlc.arg(env)::text = any(environments))
order by date_from;

-- name: OpenCABConditions :many
select c.text, coalesce(m.display_name, '') as owner, coalesce(to_char(c.due_date, 'DD/MM/YYYY'), '')::text as due
from approval_conditions c left join members m on m.tenant_id = c.tenant_id and m.id = c.owner_id
where c.status = 'open' and c.request_id = (select r.id from approval_requests r where r.element_id = $1
  and r.status in ('approved', 'approved_with_conditions') order by r.closed_at desc nulls last, r.requested_at desc limit 1)
order by c.ordinal;
