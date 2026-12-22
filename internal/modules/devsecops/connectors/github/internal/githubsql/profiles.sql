-- name: ListProfiles :many
select p.id, p.key, p.name, p.description, p.preset, p.current_version, v.definition, p.created_at, p.updated_at,
  coalesce((select array_agg(i.name order by i.name) from integrations i where i.kind = 'github' and i.config->>'profile_id' = p.id::text), '{}')::text[] as used_by
from pipeline_profiles p
join pipeline_profile_versions v on v.tenant_id = p.tenant_id and v.profile_id = p.id and v.version = p.current_version
where true order by lower(p.name);

-- name: ProfileByID :many
select p.id, p.key, p.name, p.description, p.preset, p.current_version, v.definition, p.created_at, p.updated_at,
  coalesce((select array_agg(i.name order by i.name) from integrations i where i.kind = 'github' and i.config->>'profile_id' = p.id::text), '{}')::text[] as used_by
from pipeline_profiles p
join pipeline_profile_versions v on v.tenant_id = p.tenant_id and v.profile_id = p.id and v.version = p.current_version
where p.id = $1;

-- name: ProfileVersions :many
select v.version, v.note, v.created_at, m.display_name from pipeline_profile_versions v
left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by
where v.profile_id = $1 order by v.version desc limit 100;

-- name: ProfileVersionDefinition :one
select v.version, v.note, v.created_at, m.display_name, v.definition from pipeline_profile_versions v
left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by
where v.profile_id = $1 and v.version = $2;

-- name: InsertProfile :exec
insert into pipeline_profiles (tenant_id, id, key, name, description, preset, current_version, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, 1, $6);

-- name: InsertProfileVersion :exec
insert into pipeline_profile_versions (tenant_id, profile_id, version, definition, note, created_by)
values (app_tenant(), $1, $2, $3, $4, $5);

-- name: ProfileKeyExists :one
select exists (select 1 from pipeline_profiles where key = $1);

-- name: UpdateProfileMeta :exec
update pipeline_profiles set name = $2, description = $3, updated_at = now() where id = $1;

-- name: ProfileDefinitionUnchanged :one
select (definition = sqlc.arg(definition)::jsonb)::boolean as unchanged from pipeline_profile_versions where profile_id = $1 and version = sqlc.arg(version)::int;

-- name: SetProfileVersion :exec
update pipeline_profiles set current_version = $2, updated_at = now() where id = $1;

-- name: DeleteProfile :exec
delete from pipeline_profiles where id = $1;

-- name: ProfileIDByKey :one
select id from pipeline_profiles where key = $1;

-- name: ProfileHead :one
select id, name, current_version from pipeline_profiles where id = $1;

-- name: LinkIntegrationProfile :exec
update integrations set config = jsonb_set(config, '{profile_id}', to_jsonb(sqlc.arg(profile_id)::text)), updated_at = now() where id = $1;

-- name: CurrentProfileDefinition :one
select v.definition, v.version from pipeline_profiles p
join pipeline_profile_versions v on v.tenant_id = p.tenant_id and v.profile_id = p.id and v.version = p.current_version
where p.id = $1;
