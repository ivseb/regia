-- name: ListTypeIDsWithoutRefPrefix :many
select id::text as id, key from element_types
    where tenant_id = app_tenant() and ref_prefix is null and key = any(@keys::text[]) order by key;

-- name: ApplyRefPrefix :exec
select element_type_apply_ref_prefix(app_tenant(), @type_id::uuid, @prefix::text);

-- name: TypeRefPrefix :one
select coalesce(ref_prefix, '')::text as ref_prefix from element_types where id = @type_id::uuid;

-- name: ListPreviousKeys :many
select alias from element_key_aliases where element_id = @element_id::uuid order by created_at, alias;
