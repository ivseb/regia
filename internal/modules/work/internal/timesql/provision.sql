-- name: ElementTypeID :one
select id from element_types where key = $1;

-- name: InsertWorkType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), 'work', sqlc.narg(extension), true);

-- name: InsertPlannedInRelation :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), 'pianificato in', 'contiene', true) on conflict do nothing;

-- name: AddTypesToTeamSpaces :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), t.space_id, et.id from org_units t cross join element_types et
where t.kind = 'team' and t.space_id is not null and et.key = any(sqlc.arg(keys)::text[]) on conflict do nothing;

-- name: HasProcessOf :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
	where t.key = $1);

-- name: HasField :one
select exists (select 1 from field_defs where key = $1);

-- name: MarkFieldSystem :exec
update field_defs set is_system = true where key = $1;
