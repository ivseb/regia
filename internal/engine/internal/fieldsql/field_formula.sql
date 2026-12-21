-- name: FieldDefByKey :one
select data_type, is_multi, option_set_id, settings from field_defs where key = @key::text;

-- name: OptionIDsOfSet :many
select id from options where option_set_id = @option_set_id::uuid;

-- name: ComputedFieldSettings :many
select key, settings from field_defs where data_type = 'computed';

-- name: OptionIDsByFieldKey :many
select lower(o.name)::text as name, o.id from options o join field_defs f on f.option_set_id = o.option_set_id where f.key = @key::text;
