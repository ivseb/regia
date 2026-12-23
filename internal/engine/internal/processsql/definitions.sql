-- name: ProcessKeyByRef :one
select key from process_definitions where id::text = @ref::text or key = @ref::text;

-- name: ResolveProcess :one
select id, type_id from process_definitions where id::text = @ref::text or key = @ref::text;

-- name: ListProcessDefinitions :many
select p.id, p.key, p.name, p.description, t.key as type_key, t.name as type_name, p.priority, p.applies_when, p.archived, p.updated_at,
  -- Le fasi del percorso in vigore, per mostrare in una riga come va avanti l'elemento.
  coalesce((select array_agg(ph.value->>'name' order by ph.ordinality)
    from process_versions v, jsonb_array_elements(v.definition->'phases') with ordinality ph
    where v.tenant_id = p.tenant_id and v.process_id = p.id and v.status = 'published'
      and not coalesce((ph.value->>'off_path')::boolean, false)), '{}')::text[] as phases
from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
order by t.name, p.priority, p.name;

-- name: GetProcessDefinition :one
select p.id, p.key, p.name, p.description, t.key as type_key, t.name as type_name, p.priority, p.applies_when, p.archived, p.updated_at
from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where p.id = @id::uuid;

-- name: ProcessKeyExists :one
select exists (select 1 from process_definitions where key = @key::text);

-- name: InsertProcessDefinition :exec
insert into process_definitions (tenant_id, id, key, name, description, type_id, priority, applies_when, created_by)
values (app_tenant(), @id::uuid, @key::text, @name::text, @description::text, @type_id::uuid, @priority::int, @applies_when::text, sqlc.narg(created_by)::uuid);

-- name: UpdateProcessDefinition :exec
update process_definitions set
    name = coalesce(sqlc.narg(name)::text, name), description = coalesce(sqlc.narg(description)::text, description),
    priority = coalesce(sqlc.narg(priority)::int, priority),
    applies_when = coalesce(sqlc.narg(applies_when)::text, applies_when), archived = coalesce(sqlc.narg(archived)::boolean, archived),
    updated_at = now()
where id = @id::uuid;

-- name: TouchProcessDefinition :exec
update process_definitions set updated_at = now() where id = @id::uuid;

-- name: LockProcessDefinition :exec
select 1 from process_definitions where id = @id::uuid for update;

-- name: ProcessPriorityRange :one
select count(*) as total, coalesce(min(priority), 0)::int as lowest, coalesce(max(priority), 0)::int as highest
from process_definitions where type_id = @type_id::uuid and not archived;

-- name: ProcessPriorityPeers :many
select name, applies_when from process_definitions
where type_id = @type_id::uuid and id <> @self_id::uuid and not archived and priority = @priority::int order by name;

-- name: PublishedProcessCandidates :many
select p.id, p.name, p.applies_when, v.id as version_id, v.number
from process_definitions p
join process_versions v on v.tenant_id = p.tenant_id and v.process_id = p.id and v.status = 'published'
where p.type_id = @type_id::uuid and not p.archived
order by p.priority, p.key;

-- name: ProcessOfVersion :one
select p.id, p.key, p.name, coalesce(c.id::text, '')::text as current_version_id
from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
left join process_versions c on c.process_id = p.id and c.status = 'published'
where v.id = @version_id::uuid;

-- name: ProcessRefOfVersion :one
select p.id, p.key, p.name, v.number from process_versions v
join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id where v.id = @version_id::uuid;

-- name: ProcessVariantOfVersion :one
select p.id::text as id, p.name, v.number from process_versions v
join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id where v.id = @version_id::uuid;

-- name: ProcessNameOfVersion :one
select p.name from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
where v.id = @version_id::uuid;
