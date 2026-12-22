-- name: ListImportProfiles :many
select id::text as id, name, coalesce(options->>'source', '')::text as source, mapping, updated_at from import_profiles
where target = sqlc.arg(target)::text order by lower(name);

-- name: InsertImportProfile :exec
insert into import_profiles (tenant_id, id, name, target, mapping, options, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name), sqlc.arg(target), sqlc.arg(mapping), sqlc.arg(options), sqlc.narg(created_by));

-- name: UpdateImportProfile :execrows
update import_profiles set name = sqlc.arg(name), mapping = sqlc.arg(mapping), options = sqlc.arg(options), updated_at = now()
where id::text = sqlc.arg(id)::text and target = sqlc.arg(target)::text;

-- name: DeleteImportProfile :execrows
delete from import_profiles where id::text = sqlc.arg(id)::text and target = sqlc.arg(target)::text;
