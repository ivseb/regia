-- name: CountAssessableRequirements :one
select count(*) from requirements r where r.version_id = sqlc.arg(version_id) and r.kind not in ('chapter','annex')
and not exists (select 1 from requirements c where c.parent_id = r.id);

-- name: PublishedVersionID :one
select id from framework_versions where framework_id = sqlc.arg(framework_id) and status = 'published';

-- name: SupersedeVersion :exec
update framework_versions set status = 'superseded' where id = sqlc.arg(id);

-- name: PublishVersion :exec
update framework_versions set status = 'published', published_at = now(), published_by = sqlc.narg(published_by) where id = sqlc.arg(id);

-- name: CarryControlRequirements :execrows
with m as (select o.id as old_id, n.id as new_id from requirements o join requirements n on n.ref = o.ref
  where o.version_id = sqlc.arg(old_version) and n.version_id = sqlc.arg(new_version))
update control_requirements cr set requirement_id = m.new_id from m where cr.requirement_id = m.old_id;

-- name: CarryApplicability :execrows
with m as (select o.id as old_id, n.id as new_id from requirements o join requirements n on n.ref = o.ref
  where o.version_id = sqlc.arg(old_version) and n.version_id = sqlc.arg(new_version))
update applicability a set requirement_id = m.new_id from m where a.requirement_id = m.old_id and a.rule_key is null;

-- name: CarryMappingsFrom :execrows
with m as (select o.id as old_id, n.id as new_id from requirements o join requirements n on n.ref = o.ref
  where o.version_id = sqlc.arg(old_version) and n.version_id = sqlc.arg(new_version))
update requirement_mappings x set from_requirement_id = m.new_id from m where x.from_requirement_id = m.old_id
and x.owner_tenant_id = app_tenant();

-- name: CarryMappingsTo :execrows
with m as (select o.id as old_id, n.id as new_id from requirements o join requirements n on n.ref = o.ref
  where o.version_id = sqlc.arg(old_version) and n.version_id = sqlc.arg(new_version))
update requirement_mappings x set to_requirement_id = m.new_id from m where x.to_requirement_id = m.old_id
and x.owner_tenant_id = app_tenant();

-- name: DeleteVersionApplicability :exec
delete from applicability where requirement_id in (select id from requirements where version_id = sqlc.arg(version_id));

-- name: CarryTenantFramework :exec
insert into tenant_frameworks (tenant_id, framework_version_id, status)
select app_tenant(), sqlc.arg(new_version), status from tenant_frameworks where framework_version_id = sqlc.arg(old_version) on conflict do nothing;

-- name: RetireTenantFramework :exec
update tenant_frameworks set status = 'retired' where framework_version_id = sqlc.arg(version_id);

-- name: SetTenantFrameworkStatus :exec
insert into tenant_frameworks (tenant_id, framework_version_id, status) values (app_tenant(), sqlc.arg(version_id), sqlc.arg(status))
on conflict (tenant_id, framework_version_id) do update set status = excluded.status,
  activated_at = case when excluded.status = 'active' and tenant_frameworks.status <> 'active' then now() else tenant_frameworks.activated_at end;

-- name: ResolveRequirementRefs :many
select r.id, f.key as framework_key, f.name as framework_name, r.ref, r.title, r.kind,
  (r.kind not in ('chapter','annex') and not exists (select 1 from requirements c where c.parent_id = r.id))::boolean as assessable
from unnest(sqlc.arg(frameworks)::text[], sqlc.arg(refs)::text[]) as x(fw, ref)
join frameworks f on f.key = x.fw
join framework_versions v on v.framework_id = f.id and v.status = 'published'
join requirements r on r.version_id = v.id and r.ref = x.ref
order by f.owner_tenant_id is null;
