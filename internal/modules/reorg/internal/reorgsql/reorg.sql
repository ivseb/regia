-- name: DueTenants :many
select distinct tenant_id::text from org_reorgs where status = 'scheduled' and effective_on <= current_date;

-- name: DueReorgs :many
select id::text as id, title, to_char(effective_on, 'YYYY-MM-DD') as effective_on, coalesce(failure_code, '') as failure_code,
coalesce(scheduled_by::text, created_by::text, '')::text as scheduled_by from org_reorgs
where status = 'scheduled' and effective_on <= current_date order by effective_on, created_at for update skip locked;

-- name: ListReorgs :many
select r.id::text as id, r.title, coalesce(r.note, '') as note, to_char(r.effective_on, 'YYYY-MM-DD') as effective_on, r.status,
coalesce(m.display_name, '') as created_by, r.created_at, r.applied_at, r.failed_at,
coalesce(r.failure_code, '') as failure_code, coalesce(r.failure_detail, '') as failure_detail
from org_reorgs r left join members m on m.tenant_id = r.tenant_id and m.id = r.created_by
order by r.created_at desc limit 100;

-- name: ReorgMoves :many
select m.unit_id::text as unit_id, u.name as unit_name, m.new_parent_id, coalesce(p.name, '') as new_parent_name, m.close
from org_reorg_moves m join org_units u on u.tenant_id = m.tenant_id and u.id = m.unit_id
left join org_units p on p.tenant_id = m.tenant_id and p.id = m.new_parent_id
where m.reorg_id = sqlc.arg(id) order by lower(u.name);

-- name: InsertReorg :one
insert into org_reorgs (title, note, effective_on, created_by) values (sqlc.arg(title), nullif(sqlc.arg(note)::text, ''), sqlc.arg(effective_on)::text::date, sqlc.narg(created_by))
returning id::text;

-- name: UpdateDraftReorg :execrows
update org_reorgs set title = sqlc.arg(title), note = nullif(sqlc.arg(note)::text, ''), effective_on = sqlc.arg(effective_on)::text::date
where id::text = sqlc.arg(id)::text and status = 'draft';

-- name: DeleteReorgMoves :exec
delete from org_reorg_moves where reorg_id = sqlc.arg(id);

-- name: InsertReorgMove :exec
insert into org_reorg_moves (reorg_id, unit_id, new_parent_id, close) values (sqlc.arg(reorg_id), sqlc.arg(unit_id), sqlc.narg(new_parent_id), sqlc.arg(close));

-- name: MissingUnits :one
select count(*) from unnest(sqlc.arg(ids)::uuid[]) x(id)
where not exists (select from org_units u where u.id = x.id and not u.archived);

-- name: ScheduleReorg :exec
update org_reorgs set status = 'scheduled', scheduled_by = sqlc.narg(scheduled_by) where id = sqlc.arg(id);

-- name: CancelReorg :execrows
update org_reorgs set status = 'cancelled', failed_at = null, failure_code = null, failure_detail = null where id::text = sqlc.arg(id)::text and status in ('draft', 'scheduled');

-- name: MarkReorgApplied :exec
update org_reorgs set status = 'applied', applied_at = now(), failed_at = null, failure_code = null, failure_detail = null where id = sqlc.arg(id);

-- name: MarkReorgFailed :exec
update org_reorgs set failed_at = coalesce(failed_at, now()), failure_code = sqlc.arg(code)::text, failure_detail = sqlc.arg(detail)::text where id = sqlc.arg(id);

-- name: MoveWouldCycle :one
select (sqlc.arg(new_parent_id)::uuid in (select org_subtree(sqlc.arg(unit_id)::uuid)))::boolean;

-- name: SetUnitParent :exec
update org_units set parent_id = sqlc.narg(parent_id) where id = sqlc.arg(id) and not archived;

-- name: UnitHasActiveChildren :one
select exists (select from org_units where parent_id = sqlc.arg(id)::uuid and not archived);

-- name: ArchiveUnit :exec
update org_units set archived = true where id = sqlc.arg(id);
