-- name: ListRuns :many
-- Le importazioni fatte: una prova non confermata non ha scritto niente e ruberebbe il posto a quelle da annullare.
select r.id, r.target, r.profile_id, p.name as profile_name, r.file_name, r.status, coalesce(r.rows_total, 0)::int as rows_total, coalesce(r.rows_ok, 0)::int as rows_ok,
	coalesce(r.rows_error, 0)::int as rows_error, r.rows_duplicate, r.errors, r.preview, r.dry_run, m.display_name as created_by_name, r.created_at, r.finished_at
from import_runs r left join import_profiles p on p.tenant_id = r.tenant_id and p.id = r.profile_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.created_by
where r.target = $1 and r.status <> 'preview' order by r.created_at desc limit 50;

-- name: GetRun :many
select r.id, r.target, r.profile_id, p.name as profile_name, r.file_name, r.status, coalesce(r.rows_total, 0)::int as rows_total, coalesce(r.rows_ok, 0)::int as rows_ok,
	coalesce(r.rows_error, 0)::int as rows_error, r.rows_duplicate, r.errors, r.preview, r.dry_run, m.display_name as created_by_name, r.created_at, r.finished_at
from import_runs r left join import_profiles p on p.tenant_id = r.tenant_id and p.id = r.profile_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.created_by
where r.id::text = $1;

-- name: InsertPreviewRun :exec
insert into import_runs (tenant_id, id, profile_id, target, file_name, file_sha256, status, rows_total, rows_ok, rows_error,
	rows_duplicate, errors, preview, dry_run, mapping, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.narg(profile_id), sqlc.arg(target), sqlc.arg(file_name), sqlc.arg(file_sha256), 'preview', sqlc.arg(rows_total)::int, sqlc.arg(rows_ok)::int,
	sqlc.arg(rows_error)::int, sqlc.arg(rows_duplicate)::int, sqlc.arg(errors), sqlc.arg(preview), true, sqlc.arg(mapping), sqlc.narg(created_by));

-- name: LockRunToConfirm :one
select status, target, file_sha256, mapping from import_runs where id::text = $1 and target in ('cost_entries', 'work_logs') for update;

-- name: LockRunToRollback :one
select status, target from import_runs where id::text = $1 and target in ('cost_entries', 'work_logs') for update;

-- name: FinishRun :exec
update import_runs set status = 'done', dry_run = false, rows_total = sqlc.arg(rows_total)::int, rows_ok = sqlc.arg(rows_ok)::int, rows_error = sqlc.arg(rows_error)::int,
	rows_duplicate = sqlc.arg(rows_duplicate)::int, errors = sqlc.arg(errors), finished_at = now() where id = sqlc.arg(id);

-- name: MarkRunRolledBack :exec
update import_runs set status = 'rolled_back', finished_at = now() where id = $1;

-- name: DeleteRunCosts :execrows
delete from cost_entries where import_run_id = $1;

-- name: DeleteRunHours :execrows
delete from work_logs where import_run_id = $1;

-- name: InsertImportedCosts :execrows
insert into cost_entries (tenant_id, id, element_id, cost_category_id, org_unit_id, source, source_ref, entry_date, kind,
	amount_cents, currency, amount_base_cents, fx_rate, capitalizable, description, supplier, import_run_id, created_by, order_id)
select app_tenant(), gen_random_uuid(), e, c, case when un then null else u::uuid end, 'import', r, d, k, a, cur, b, x::numeric, cap, de, case when sn then null else su end, sqlc.arg(run_id)::uuid, sqlc.narg(created_by)::uuid, nullif(o, '')::uuid
from unnest(sqlc.arg(elements)::uuid[], sqlc.arg(categories)::uuid[], sqlc.arg(units)::text[], sqlc.arg(unit_nulls)::bool[], sqlc.arg(refs)::text[], sqlc.arg(dates)::date[],
            sqlc.arg(kinds)::text[], sqlc.arg(amounts)::bigint[], sqlc.arg(currencies)::text[], sqlc.arg(bases)::bigint[], sqlc.arg(rates)::text[],
            sqlc.arg(caps)::bool[], sqlc.arg(descriptions)::text[], sqlc.arg(suppliers)::text[], sqlc.arg(supplier_nulls)::bool[], sqlc.arg(orders)::text[])
     as t(e, c, u, un, r, d, k, a, cur, b, x, cap, de, su, sn, o)
on conflict (tenant_id, source_ref) where source = 'import' and source_ref is not null do nothing;

-- name: InsertImportedHours :many
insert into work_logs (tenant_id, id, element_id, member_id, work_date, minutes, role_key, activity_type, capitalizable,
	text, source_ref, import_run_id, created_by)
select app_tenant(), gen_random_uuid(), e, m, d, n, case when ron then null else ro end, ac, cap, nullif(te, ''), r, sqlc.arg(run_id)::uuid, sqlc.narg(created_by)::uuid
from unnest(sqlc.arg(elements)::uuid[], sqlc.arg(members)::uuid[], sqlc.arg(dates)::date[], sqlc.arg(minutes)::int[], sqlc.arg(roles)::text[], sqlc.arg(role_nulls)::bool[],
            sqlc.arg(activities)::text[], sqlc.arg(caps)::bool[], sqlc.arg(texts)::text[], sqlc.arg(refs)::text[])
     as t(e, m, d, n, ro, ron, ac, cap, te, r)
on conflict (tenant_id, source_ref) where source_ref is not null do nothing
returning id::text as id;
