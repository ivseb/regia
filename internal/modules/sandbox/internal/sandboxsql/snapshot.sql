-- name: ListSnapOptions :many
select option_set_id::text as option_set_id, name, color, ordinal, archived, category, labels from options;

-- name: ListSnapFields :many
select key, name, data_type, is_multi, settings, aliases, help, default_value, archived, option_set_id from field_defs order by key;

-- name: ListSnapTypeFields :many
select tf.type_id::text as type_id, f.key, tf.required, tf.default_value, tf.ordinal, tf.is_private, tf.show_in_list, tf.condition,
  tf.section, tf.visible_when, tf.required_from, tf.editable_until
from type_fields tf join field_defs f on f.id = tf.field_id where tf.space_id is null;

-- name: ListSnapTypes :many
select id::text as id, key, name, plural_name, description, icon, color, portal_enabled, (archived_at is not null)::bool as archived, labels
from element_types order by key;

-- name: ListTypeDataLocks :many
select type_id::text as type_id, data_key, editable_until from type_data_locks;

-- name: ListTypeLockCorrections :many
select type_id::text as type_id, data_key, roles from type_lock_corrections;

-- name: ListTypeLockModes :many
select type_id::text as type_id, mode from type_lock_settings;

-- name: ListSnapProcesses :many
select d.key, d.name, d.description, t.key as type_key, d.priority, d.applies_when, d.archived, v.definition
from process_definitions d join element_types t on t.id = d.type_id
join process_versions v on v.process_id = d.id and v.status = 'published' order by d.key;

-- name: ListSnapGates :many
select environment, mode, rules, override_enabled, override_hours from gate_policies order by environment;

-- name: ListSnapBodies :many
select id::text as id, name, kind, description, approval_limit_cents, quorum, archived, inline_decision from governance_bodies order by name;

-- name: ListSnapCatalogs :many
select key, name, description, definition from requirement_catalogs where status = 'published' order by key;
