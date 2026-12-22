-- name: SpaceTemplates :many
select t.id::text as id, coalesce(s.key, '')::text as space_key, t.key, t.name, t.description, t.body, t.controlled, t.review_months, t.archived
from kb_templates t left join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id
where t.space_id is null or t.space_id = sqlc.arg(space_id)::uuid
order by t.space_id nulls first, t.ordinal, t.name;

-- name: CommonTemplates :many
select id::text as id, key, name, description, body, controlled, review_months, archived
from kb_templates where space_id is null order by ordinal, name;

-- name: InsertTemplate :execrows
insert into kb_templates (tenant_id, id, space_id, key, name, description, body, controlled, review_months, ordinal)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.narg(space_id)::uuid, sqlc.arg(key)::text, sqlc.arg(name)::text, sqlc.arg(description)::text, sqlc.arg(body)::text,
  sqlc.arg(controlled)::bool, sqlc.narg(review_months)::int,
  (select coalesce(max(ordinal), 0) + 10 from kb_templates where space_id is not distinct from sqlc.narg(space_id)::uuid))
on conflict do nothing;

-- name: LockTemplate :one
select t.space_id, coalesce(s.key, '')::text as space_key from kb_templates t
left join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id where t.id::text = sqlc.arg(id)::text for update of t;

-- name: UpdateTemplate :exec
update kb_templates set name = coalesce(sqlc.narg(name)::text, name), description = coalesce(sqlc.narg(description)::text, description),
	body = coalesce(sqlc.narg(body)::text, body), controlled = coalesce(sqlc.narg(controlled)::bool, controlled),
	review_months = case when sqlc.arg(set_months)::boolean then nullif(sqlc.narg(review_months)::int, 0) else review_months end,
	archived = coalesce(sqlc.narg(archived)::bool, archived)
where id = sqlc.arg(id)::uuid;

-- name: TemplateByID :one
select t.id::text as id, coalesce(s.key, '')::text as space_key, t.key, t.name, t.description, t.body, t.controlled, t.review_months, t.archived
from kb_templates t left join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id where t.id = sqlc.arg(id)::uuid;

-- name: TemplateFor :one
select id::text as id, key, name, body, controlled, review_months from kb_templates
where not archived and (space_id is null or space_id = sqlc.arg(space_id)::uuid) and (id::text = sqlc.arg(ref)::text or key = sqlc.arg(ref)::text)
order by space_id nulls last limit 1;
