-- name: ExportPages :many
select e.id::text as id, e.title, e.body, k.version, k.approved_version from elements e
join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id where e.id = any(sqlc.arg(ids)::uuid[]);

-- name: VersionTitleBody :one
select title, body from page_versions where element_id = sqlc.arg(page_id)::uuid and version = sqlc.arg(version)::int;

-- name: SetImportedElementBody :exec
update elements set body = sqlc.arg(body)::jsonb, body_text = sqlc.arg(body_text)::text where id = sqlc.arg(id)::uuid;

-- name: SetImportedVersionBody :exec
update page_versions set body = sqlc.arg(body)::jsonb where element_id = sqlc.arg(page_id)::uuid and version = 1;
