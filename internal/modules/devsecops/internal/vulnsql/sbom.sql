-- name: InsertComponents :exec
insert into components (tenant_id, id, purl, name, version, license)
select app_tenant(), gen_random_uuid(), p, n, nullif(v, ''), nullif(l, '') from unnest(sqlc.arg(purls)::text[], sqlc.arg(names)::text[], sqlc.arg(versions)::text[], sqlc.arg(licenses)::text[]) t(p, n, v, l)
on conflict (tenant_id, purl) do nothing;

-- name: CompleteComponentLicenses :exec
update components c set license = t.l from unnest(sqlc.arg(purls)::text[], sqlc.arg(licenses)::text[]) t(p, l)
where c.purl = t.p and c.license is null and t.l <> '';

-- name: ComponentIDsByPurl :many
select purl, id::text as id from components where purl = any(sqlc.arg(purls)::text[]);

-- name: FindSBOM :one
select id::text, document_sha256, has_graph from sboms
where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)::text) and digest = sqlc.arg(digest)::text and format = sqlc.arg(format)::text;

-- name: DeleteSBOMComponents :exec
delete from sbom_components where sbom_id = sqlc.arg(sbom_id);

-- name: DeleteSBOMEdges :exec
delete from sbom_edges where sbom_id = sqlc.arg(sbom_id);

-- name: ReplaceSBOM :exec
update sboms set document_sha256 = sqlc.arg(document_sha256), spec_version = sqlc.narg(spec_version), components = sqlc.arg(components), received_at = now(), has_graph = false
where id = sqlc.arg(id);

-- name: InsertSBOM :exec
insert into sboms (tenant_id, id, service_id, version, digest, format, spec_version, document_sha256, components)
values (app_tenant(), sqlc.arg(id), sqlc.arg(service_id), sqlc.arg(version), sqlc.arg(digest), sqlc.arg(format), sqlc.narg(spec_version), sqlc.arg(document_sha256), sqlc.arg(components));

-- name: InsertSBOMComponents :exec
insert into sbom_components (tenant_id, sbom_id, component_id, scope)
select app_tenant(), sqlc.arg(sbom_id), c, nullif(sc, '') from unnest(sqlc.arg(component_ids)::uuid[], sqlc.arg(scopes)::text[]) as t(c, sc) on conflict do nothing;

-- name: TouchComponentUsages :exec
insert into component_usages (tenant_id, application_element_id, component_id)
select app_tenant(), sqlc.arg(application_id), c from unnest(sqlc.arg(component_ids)::uuid[]) c
on conflict (tenant_id, application_element_id, component_id) do update set last_seen = now();

-- name: VersionOfDigest :one
select v::text from (
  select r.version v, r.released_at at from releases r join services s on s.tenant_id = r.tenant_id and s.id = r.service_id
  where lower(s.name) = lower(sqlc.arg(service)::text) and r.digest = sqlc.arg(digest)::text
  union all
  select d.version, d.started_at from deployments d join services s on s.tenant_id = d.tenant_id and s.id = d.service_id
  where lower(s.name) = lower(sqlc.arg(service)::text) and d.digest = sqlc.arg(digest)::text) x order by at desc limit 1;

-- name: InsertSBOMEdges :exec
insert into sbom_edges (tenant_id, sbom_id, from_component_id, to_component_id)
select app_tenant(), sqlc.arg(sbom_id), nullif(f, '')::uuid, t::uuid from unnest(sqlc.arg(froms)::text[], sqlc.arg(tos)::text[]) as x(f, t) on conflict do nothing;

-- name: MarkSBOMHasGraph :exec
update sboms set has_graph = true where id = sqlc.arg(sbom_id);
