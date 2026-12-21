-- name: TypeIDByKey :one
select id::text as id from element_types where key = @key::text;

-- name: TypeKeyExists :one
select exists (select 1 from element_types where key = @key::text) as ok;

-- name: ListEnumOptionNames :many
select name from options where option_set_id = @option_set_id::uuid and not archived order by ordinal;
