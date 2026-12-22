-- name: PlanRows :many
-- Le righe nell'ordine del piano (le archiviate solo se all_rows).
select r.key, r.name, r.condition, r.phase_name as phase, r.author_role, coalesce(ag.name, '')::text as author_group, r.reviewer_role,
  r.approver_role, coalesce(pg.name, '')::text as approver_group, r.template_key as template, r.source, r.archived
from document_plan_rows r
left join groups ag on ag.tenant_id = r.tenant_id and ag.id = r.author_group_id
left join groups pg on pg.tenant_id = r.tenant_id and pg.id = r.approver_group_id
where (sqlc.arg(all_rows)::bool or not r.archived) order by r.ordinal, r.name, r.key;

-- name: PlanSettings :one
select space_key, gate_mode from document_plan_settings;

-- name: SaveSettings :exec
insert into document_plan_settings (tenant_id, space_key, gate_mode) values (app_tenant(), sqlc.arg(space_key), sqlc.arg(gate_mode))
on conflict (tenant_id) do update set space_key = excluded.space_key, gate_mode = excluded.gate_mode;

-- name: SaveRow :exec
insert into document_plan_rows (tenant_id, key, name, condition, phase_name, author_role, author_group_id,
    reviewer_role, approver_role, approver_group_id, template_key, source, ordinal, archived)
values (app_tenant(), sqlc.arg(key), sqlc.arg(name), sqlc.arg(condition), sqlc.arg(phase_name), sqlc.arg(author_role),
  (select id from groups where name = nullif(sqlc.arg(author_group)::text, '')), sqlc.arg(reviewer_role), sqlc.arg(approver_role),
  (select id from groups where name = nullif(sqlc.arg(approver_group)::text, '')), sqlc.arg(template_key), sqlc.arg(source), sqlc.arg(ordinal), sqlc.arg(archived))
on conflict (tenant_id, key) do update set name = excluded.name, condition = excluded.condition, phase_name = excluded.phase_name,
  author_role = excluded.author_role, author_group_id = excluded.author_group_id, reviewer_role = excluded.reviewer_role,
  approver_role = excluded.approver_role, approver_group_id = excluded.approver_group_id, template_key = excluded.template_key,
  source = excluded.source, ordinal = excluded.ordinal, archived = excluded.archived;

-- name: ArchiveMissingRows :execrows
update document_plan_rows set archived = true where not archived and not (key = any(sqlc.arg(keys)::text[]));

-- name: RoleOnObjectsExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes))::bool as found;

-- name: GroupExists :one
select exists (select 1 from groups where name = sqlc.arg(name)::text)::bool as found;

-- name: HasKnowledgeSpace :one
select exists (select 1 from spaces where kind = 'knowledge' and not archived)::bool as found;

-- name: CurrentVersion :one
select coalesce(max(version), 0)::int as version from document_plan_versions;

-- name: InsertInitialVersion :exec
insert into document_plan_versions (tenant_id, version, rows, settings, created_by, created_at)
values (app_tenant(), 1, sqlc.arg(rows), sqlc.arg(settings), null, null);

-- name: InsertVersion :exec
insert into document_plan_versions (tenant_id, version, rows, settings, created_by, created_at, restored_from)
values (app_tenant(), sqlc.arg(version), sqlc.arg(rows), sqlc.arg(settings), sqlc.narg(created_by), now(), sqlc.narg(restored_from));

-- name: History :many
select v.version, v.created_at, m.display_name as created_by, v.restored_from, v.rows, v.settings
from document_plan_versions v left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by
order by v.version desc;

-- name: CountExistingDocs :one
select count(*)::int as n from ext_deliverable d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null
where d.internal and d.status <> 'cancelled' and d.plan_row_key = any(sqlc.arg(row_keys)::text[]);
