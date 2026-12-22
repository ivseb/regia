-- name: TemplateVersions :many
select q.id, q.key, q.version, q.status, q.name, q.notes, q.created_at, q.published_at, pm.display_name as published_by,
       (select count(*) from ext_review r where r.tenant_id = q.tenant_id and r.template_id = q.id)::int as reviews, q.definition
from questionnaire_templates q
left join members pm on pm.tenant_id = q.tenant_id and pm.id = q.published_by
where (sqlc.narg(key)::text is null or q.key = sqlc.narg(key)::text) and (sqlc.narg(version)::int is null or q.version = sqlc.narg(version)::int)
order by q.key, q.version desc;

-- name: UpdateTemplateDraft :execrows
update questionnaire_templates set definition = $2, name = $3, description = $4, notes = $5, created_by = $6, created_at = now()
where key = $1 and status = 'draft';

-- name: InsertTemplateDraft :exec
insert into questionnaire_templates (tenant_id, id, key, version, status, name, description, definition, notes, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), (select coalesce(max(version), 0) + 1 from questionnaire_templates where key = sqlc.arg(key)), 'draft',
  sqlc.arg(name), sqlc.arg(description), sqlc.arg(definition), sqlc.arg(notes), sqlc.narg(created_by));

-- name: DeleteTemplateDraft :execrows
delete from questionnaire_templates where key = $1 and status = 'draft';

-- name: LockTemplateDraft :one
select id, version, definition from questionnaire_templates where key = $1 and status = 'draft' for update;

-- name: SupersedePublishedTemplate :exec
update questionnaire_templates set status = 'superseded' where key = $1 and status = 'published';

-- name: SetTemplateNotes :exec
update questionnaire_templates set notes = $2 where id = $1;

-- name: PublishTemplateDraft :exec
update questionnaire_templates set status = 'published', published_by = $2, published_at = now() where id = $1;

-- name: TemplateDefinition :one
select definition, status, version from questionnaire_templates where id = $1;

-- name: PublishedTemplateDefinition :one
select definition from questionnaire_templates where key = $1 and status = 'published';

-- name: PublishedTemplates :many
select key, definition, notes from questionnaire_templates where status = 'published' order by key;

-- name: TemplateKeyOf :one
select key from questionnaire_templates where id = $1;

-- name: PublishedCatalog :one
select definition from requirement_catalogs where key = $1 and status = 'published';
