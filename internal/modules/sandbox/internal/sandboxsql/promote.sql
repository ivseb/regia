-- name: ArchiveFieldByKey :exec
update field_defs set archived = true, updated_at = now() where key = sqlc.arg(key)::text;

-- name: GetFieldOptionSetID :one
select option_set_id from field_defs where key = sqlc.arg(key)::text;

-- name: FieldKeyExists :one
select exists (select 1 from field_defs where key = sqlc.arg(key)::text);

-- name: UpdateOptionByName :execrows
update options set color = sqlc.narg(color), ordinal = sqlc.arg(ordinal)::int, archived = sqlc.arg(archived)::bool, category = sqlc.narg(category), labels = sqlc.arg(labels)::jsonb
where option_set_id = sqlc.arg(option_set_id)::uuid and name = sqlc.arg(name)::text;

-- name: UpdateFieldDef :exec
update field_defs set name = sqlc.arg(name)::text, help = sqlc.arg(help)::text, default_value = sqlc.narg(default_value)::jsonb,
  settings = sqlc.arg(settings)::jsonb, aliases = sqlc.arg(aliases)::text[], archived = sqlc.arg(archived)::bool, updated_at = now()
where key = sqlc.arg(key)::text;

-- name: ArchiveTypeByKey :exec
update element_types set archived_at = now(), updated_at = now() where key = sqlc.arg(key)::text and archived_at is null;

-- name: GetElementTypeID :one
select id::text as id from element_types where key = sqlc.arg(key)::text;

-- name: UpdateElementType :exec
update element_types set name = sqlc.arg(name)::text, plural_name = sqlc.narg(plural_name), description = sqlc.arg(description)::text,
  icon = sqlc.narg(icon), color = sqlc.narg(color), portal_enabled = sqlc.arg(portal_enabled)::bool,
  labels = coalesce(sqlc.narg(labels)::jsonb, labels),
  archived_at = case when sqlc.arg(archived)::bool then coalesce(archived_at, now()) else null end, updated_at = now()
where id = sqlc.arg(id)::uuid;

-- name: DeleteTypeDataLocks :exec
delete from type_data_locks where type_id = sqlc.arg(type_id)::uuid;

-- name: DeleteTypeLockCorrections :exec
delete from type_lock_corrections where type_id = sqlc.arg(type_id)::uuid;

-- name: InsertTypeLockCorrection :exec
insert into type_lock_corrections (tenant_id, type_id, data_key, roles, updated_by)
values (app_tenant(), sqlc.arg(type_id)::uuid, sqlc.arg(data_key)::text, sqlc.arg(roles)::text[], sqlc.narg(updated_by)::uuid);

-- name: DeleteTypeLockSettings :exec
delete from type_lock_settings where type_id = sqlc.arg(type_id)::uuid;

-- name: InsertTypeDataLock :exec
insert into type_data_locks (tenant_id, type_id, data_key, editable_until, updated_by)
values (app_tenant(), sqlc.arg(type_id)::uuid, sqlc.arg(data_key)::text, sqlc.arg(editable_until)::text, sqlc.narg(updated_by)::uuid);

-- name: UpsertTypeLockSettings :exec
insert into type_lock_settings (tenant_id, type_id, mode, decided_at, decided_by)
values (app_tenant(), sqlc.arg(type_id)::uuid, sqlc.arg(mode)::text, now(), sqlc.narg(decided_by)::uuid)
on conflict (tenant_id, type_id) do update set mode = excluded.mode, decided_at = now(), decided_by = excluded.decided_by;

-- name: GetFieldIDByKey :one
select id::text as id from field_defs where key = sqlc.arg(key)::text;

-- name: UpdateTypeField :execrows
update type_fields set required = sqlc.arg(required)::bool, default_value = sqlc.narg(default_value)::jsonb, ordinal = sqlc.arg(ordinal)::int,
  is_private = sqlc.arg(is_private)::bool, show_in_list = sqlc.arg(show_in_list)::bool, condition = sqlc.narg(condition)::jsonb,
  section = sqlc.arg(section)::text, visible_when = sqlc.arg(visible_when)::text, required_from = sqlc.arg(required_from)::text,
  editable_until = coalesce(sqlc.narg(editable_until)::text, '')
where type_id = sqlc.arg(type_id)::uuid and field_id = sqlc.arg(field_id)::uuid and space_id is null;

-- name: InsertTypeField :exec
insert into type_fields (tenant_id, id, type_id, field_id, required, default_value, ordinal, is_private, show_in_list, condition,
  section, visible_when, required_from, editable_until)
values (app_tenant(), gen_random_uuid(), sqlc.arg(type_id)::uuid, sqlc.arg(field_id)::uuid, sqlc.arg(required)::bool, sqlc.narg(default_value)::jsonb,
  sqlc.arg(ordinal)::int, sqlc.arg(is_private)::bool, sqlc.arg(show_in_list)::bool, sqlc.narg(condition)::jsonb, sqlc.arg(section)::text,
  sqlc.arg(visible_when)::text, sqlc.arg(required_from)::text, coalesce(sqlc.narg(editable_until)::text, ''));

-- name: DeleteTypeFieldsExcept :exec
delete from type_fields where type_id = sqlc.arg(type_id)::uuid and space_id is null and not (field_id = any(sqlc.arg(keep)::uuid[]));

-- name: ProcessExists :one
select exists (select 1 from process_definitions where key = sqlc.arg(key)::text);

-- name: DeleteGatePolicy :exec
delete from gate_policies where environment = sqlc.arg(environment)::text;

-- name: UpdateGatePolicy :execrows
update gate_policies set mode = sqlc.arg(mode)::text, rules = sqlc.arg(rules)::jsonb, override_enabled = sqlc.arg(override_enabled)::bool,
  override_hours = sqlc.arg(override_hours)::int, updated_by = sqlc.arg(updated_by)::uuid, updated_at = now()
where environment = sqlc.arg(environment)::text;

-- name: InsertGatePolicy :exec
insert into gate_policies (tenant_id, id, environment, mode, rules, override_enabled, override_hours, updated_by)
values (app_tenant(), gen_random_uuid(), sqlc.arg(environment)::text, sqlc.arg(mode)::text, sqlc.arg(rules)::jsonb, sqlc.arg(override_enabled)::bool,
  sqlc.arg(override_hours)::int, sqlc.arg(updated_by)::uuid);

-- name: ArchiveBody :exec
update governance_bodies set archived = true where id = sqlc.arg(id)::uuid;

-- name: UpdateBody :execrows
update governance_bodies set name = sqlc.arg(name)::text, kind = sqlc.arg(kind)::text, description = sqlc.arg(description)::text,
  approval_limit_cents = sqlc.narg(approval_limit_cents)::bigint, quorum = sqlc.narg(quorum)::smallint, archived = sqlc.arg(archived)::bool,
  inline_decision = sqlc.arg(inline_decision)::bool
where id = sqlc.arg(id)::uuid;

-- name: InsertBody :exec
insert into governance_bodies (tenant_id, id, name, kind, description, approval_limit_cents, quorum, archived, inline_decision)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(name)::text, sqlc.arg(kind)::text, sqlc.arg(description)::text, sqlc.narg(approval_limit_cents)::bigint,
  sqlc.narg(quorum)::smallint, sqlc.arg(archived)::bool, sqlc.arg(inline_decision)::bool);

-- name: NextCatalogVersion :one
select (coalesce(max(version), 0) + 1)::int as next_version from requirement_catalogs where key = sqlc.arg(key)::text;

-- name: SupersedeCatalog :exec
update requirement_catalogs set status = 'superseded' where key = sqlc.arg(key)::text and status = 'published';

-- name: InsertCatalog :exec
insert into requirement_catalogs (tenant_id, id, key, version, status, name, description, definition, notes, created_by, published_by, published_at)
values (app_tenant(), gen_random_uuid(), sqlc.arg(key)::text, sqlc.arg(version)::int, 'published', sqlc.arg(name)::text, sqlc.arg(description)::text,
  sqlc.arg(definition)::jsonb, sqlc.arg(notes)::text, sqlc.arg(member_id)::uuid, sqlc.arg(member_id)::uuid, now());

-- name: SpaceExists :one
select exists (select 1 from spaces where id = sqlc.arg(id)::uuid);
