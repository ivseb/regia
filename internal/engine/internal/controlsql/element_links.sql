-- name: ElementLinkSettings :many
select key, enabled, from_phase, to_phase from element_links;

-- name: ElementLinkSetting :one
select enabled, from_phase, to_phase from element_links where key = @key::text;

-- name: SaveElementLink :exec
insert into element_links (tenant_id, key, enabled, from_phase, to_phase, updated_by)
values (app_tenant(), @key::text, @enabled::boolean, @from_phase::text, @to_phase::text, sqlc.narg(updated_by)::uuid)
on conflict (tenant_id, key) do update set enabled = excluded.enabled, from_phase = excluded.from_phase,
    to_phase = excluded.to_phase, updated_by = excluded.updated_by, updated_at = now();

-- name: TypeKeyOfElement :one
select t.key from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id where e.id = @id::uuid;
