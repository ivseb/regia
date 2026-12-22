-- name: ListFrameworks :many
select f.id, f.key, f.name, f.kind, coalesce(f.jurisdiction, '')::text as jurisdiction, coalesce(f.publisher, '')::text as publisher, f.description,
  (f.owner_tenant_id is null)::boolean as system, f.starter
from frameworks f order by f.owner_tenant_id is null, f.name;

-- name: ListFrameworksByKey :many
select f.id, f.key, f.name, f.kind, coalesce(f.jurisdiction, '')::text as jurisdiction, coalesce(f.publisher, '')::text as publisher, f.description,
  (f.owner_tenant_id is null)::boolean as system, f.starter
from frameworks f where f.key = sqlc.arg(key) order by f.owner_tenant_id is null, f.name;

-- name: FrameworkVersions :many
select v.id, v.version, v.status, v.effective_from, coalesce(v.source_url, '')::text as source_url, coalesce(v.license_note, '')::text as license_note,
  v.notes, v.published_at,
  (select count(*) from requirements r where r.version_id = v.id)::bigint as items,
  (select count(*) from requirements r where r.version_id = v.id and r.kind not in ('chapter','annex')
    and not exists (select 1 from requirements c where c.parent_id = r.id))::bigint as assessable
from framework_versions v where v.framework_id = sqlc.arg(framework_id) order by v.created_at desc;

-- name: TenantFrameworkStatus :one
select status from tenant_frameworks where framework_version_id = sqlc.arg(version_id);

-- name: VersionItems :many
select r.id, r.ref, coalesce(p.ref, '')::text as parent, r.kind, r.title, coalesce(r.body, '')::text as summary,
  (r.kind not in ('chapter','annex') and not exists (select 1 from requirements c where c.parent_id = r.id))::boolean as assessable, r.metadata
from requirements r left join requirements p on p.id = r.parent_id
where r.version_id = sqlc.arg(version_id) order by r.ordinal, r.ref;

-- name: OwnFrameworkID :one
select id from frameworks where owner_tenant_id = app_tenant() and key = sqlc.arg(key);

-- name: InsertFramework :exec
insert into frameworks (id, owner_tenant_id, key, name, kind, jurisdiction, publisher, description, starter)
values (sqlc.arg(id), app_tenant(), sqlc.arg(key), sqlc.arg(name), sqlc.arg(kind), sqlc.narg(jurisdiction), sqlc.narg(publisher), sqlc.arg(description), sqlc.narg(starter));

-- name: UpdateFramework :exec
update frameworks set name = sqlc.arg(name), kind = sqlc.arg(kind), jurisdiction = sqlc.narg(jurisdiction), publisher = sqlc.narg(publisher),
  description = sqlc.arg(description), updated_at = now()
where id = sqlc.arg(id);

-- name: FrameworkVersionTaken :one
select exists (select 1 from framework_versions where framework_id = sqlc.arg(framework_id) and version = sqlc.arg(version) and status <> 'draft');

-- name: DraftVersionID :one
select id from framework_versions where framework_id = sqlc.arg(framework_id) and status = 'draft';

-- name: InsertDraftVersion :exec
insert into framework_versions (id, framework_id, version, effective_from, source_url, license_note, notes, status, created_by)
values (sqlc.arg(id), sqlc.arg(framework_id), sqlc.arg(version), sqlc.narg(effective_from), sqlc.narg(source_url), sqlc.narg(license_note),
  sqlc.arg(notes), 'draft', sqlc.narg(created_by));

-- name: DeleteVersionRequirements :exec
delete from requirements where version_id = sqlc.arg(version_id);

-- name: UpdateDraftVersion :exec
update framework_versions set version = sqlc.arg(version), effective_from = sqlc.narg(effective_from), source_url = sqlc.narg(source_url),
  license_note = sqlc.narg(license_note), notes = sqlc.arg(notes)
where id = sqlc.arg(id);

-- name: InsertRequirement :exec
insert into requirements (id, version_id, parent_id, ref, title, body, kind, ordinal, metadata)
values (sqlc.arg(id), sqlc.arg(version_id), sqlc.narg(parent_id), sqlc.arg(ref), sqlc.arg(title), sqlc.narg(body), sqlc.arg(kind), sqlc.arg(ordinal), sqlc.arg(metadata));

-- name: DeleteVersion :exec
delete from framework_versions where id = sqlc.arg(id);

-- name: DeleteFramework :exec
delete from frameworks where id = sqlc.arg(id);
