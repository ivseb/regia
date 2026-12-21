-- name: ListTemplates :many
select key, name, description, phases, archived from plan_templates order by lower(name), key;

-- name: SaveTemplate :exec
insert into plan_templates (tenant_id, key, name, description, phases, archived)
values (app_tenant(), $1, $2, $3, $4, $5)
on conflict (tenant_id, key) do update set name = excluded.name, description = excluded.description,
  phases = excluded.phases, archived = excluded.archived;

-- name: TemplatePhases :one
select phases from plan_templates where key = $1 and not archived;

-- name: HasTemplate :one
select exists (select 1 from plan_templates where key = $1 and not archived);

-- name: ProjectTemplate :one
select template from ext_project where element_id = $1;
