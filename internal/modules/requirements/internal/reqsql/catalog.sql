-- name: CheckNames :many
select k::text from (
	select lower(c->>'name') k from (select checks from releases order by released_at desc limit 300) r, jsonb_array_elements(r.checks) c
	union select lower(c->>'name') from (select checks from check_runs order by at desc limit 300) x, jsonb_array_elements(x.checks) c
	union select verification_check from ext_requirement where verification_check is not null
	union select unnest(array['secret_scan', 'sca_block'])) all_checks
where k is not null and k <> '' order by 1 limit 200;

-- name: VerifierTeamExists :one
select exists (select 1 from org_units where (code = sqlc.arg(ref)::text or id::text = sqlc.arg(ref)::text) and kind <> 'supplier' and not archived)
  or exists (select 1 from advice_areas where key = sqlc.arg(ref)::text);

-- name: ObjectRoleExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes));

-- name: ActiveCatalogVersions :many
select c.id::text as id, c.key, c.version, c.status, c.name, c.description, c.definition, c.notes, c.created_at, c.published_at, m.display_name
from requirement_catalogs c left join members m on m.tenant_id = c.tenant_id and m.id = c.published_by
where c.status in ('draft','published') order by c.key, c.version;

-- name: CatalogVersionsByKey :many
select c.id::text as id, c.key, c.version, c.status, c.name, c.description, c.definition, c.notes, c.created_at, c.published_at, m.display_name
from requirement_catalogs c left join members m on m.tenant_id = c.tenant_id and m.id = c.published_by
where c.key = $1 order by c.version desc;

-- name: CountCatalogRequirements :one
select count(*)::int from ext_requirement where catalog_key = sqlc.arg(catalog_key)::text;

-- name: UpdateCatalogDraft :execrows
update requirement_catalogs set definition = $2, name = $3, description = $4, notes = $5, created_by = sqlc.narg(created_by), created_at = now()
where key = $1 and status = 'draft';

-- name: InsertCatalogDraft :exec
insert into requirement_catalogs (tenant_id, id, key, version, status, name, description, definition, notes, created_by)
values (app_tenant(), $1, sqlc.arg(key), (select coalesce(max(version), 0) + 1 from requirement_catalogs where key = sqlc.arg(key)), 'draft',
        $2, $3, $4, $5, sqlc.narg(created_by));

-- name: DeleteCatalogDraft :execrows
delete from requirement_catalogs where key = $1 and status = 'draft';

-- name: LockCatalogDraft :one
select id::text as id, version, definition from requirement_catalogs where key = $1 and status = 'draft' for update;

-- name: SupersedeCatalog :exec
update requirement_catalogs set status = 'superseded' where key = $1 and status = 'published';

-- name: SetCatalogNotes :exec
update requirement_catalogs set notes = $2 where id = $1;

-- name: PublishCatalog :exec
update requirement_catalogs set status = 'published', published_by = sqlc.narg(published_by), published_at = now() where id = $1;

-- name: PublishedCatalogID :one
select id::text from requirement_catalogs where key = $1 and status = 'published';

-- name: CatalogDefinition :one
select definition, version from requirement_catalogs where id = $1;

-- name: PublishedCatalogs :many
select key, definition, notes from requirement_catalogs where status = 'published' order by key;
