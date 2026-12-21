-- name: ProcessKeysOfType :many
select key from process_definitions where type_id = @type_id::uuid;

-- name: TypeFieldByKey :one
select f.id, tf.editable_until from type_fields tf join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
where tf.type_id = @type_id::uuid and tf.space_id is null and f.key = @key::text;

-- name: SetTypeFieldLock :exec
update type_fields set editable_until = @until::text where type_id = @type_id::uuid and field_id = @field_id::uuid and space_id is null;

-- name: DeleteTypeDataLock :exec
delete from type_data_locks where type_id = @type_id::uuid and data_key = @data_key::text;

-- name: UpsertTypeDataLock :exec
insert into type_data_locks (tenant_id, type_id, data_key, editable_until, updated_by) values (app_tenant(), @type_id::uuid, @data_key::text, @until::text, sqlc.narg(updated_by)::uuid)
on conflict (tenant_id, type_id, data_key) do update set editable_until = excluded.editable_until, updated_at = now(), updated_by = excluded.updated_by;

-- name: InsertTypeDataLockIfMissing :exec
insert into type_data_locks (tenant_id, type_id, data_key, editable_until, updated_by) values (app_tenant(), @type_id::uuid, @data_key::text, @until::text, sqlc.narg(updated_by)::uuid)
on conflict do nothing;

-- name: MarkTypeLocksConfigured :exec
insert into type_lock_settings (tenant_id, type_id, mode, decided_at, decided_by) values (app_tenant(), @type_id::uuid, 'configured', now(), sqlc.narg(decided_by)::uuid)
on conflict (tenant_id, type_id) do update set mode = 'configured', decided_at = now(), decided_by = excluded.decided_by;

-- name: DismissTypeLockProposal :exec
update type_lock_settings set mode = 'dismissed', decided_at = now(), decided_by = sqlc.narg(decided_by)::uuid where type_id = @type_id::uuid;

-- name: TypeLockMode :one
select mode from type_lock_settings where type_id = @type_id::uuid;

-- name: TypeDataLocks :many
select data_key, editable_until from type_data_locks where type_id = @type_id::uuid;

-- name: StatePhaseNamesOfElement :many
select (added->>'name')::text as name from activities
where element_id = @element_id::uuid and kind = 'state' and added->>'name' is not null order by created_at desc, id desc limit 200;
