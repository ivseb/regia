-- name: SBOMEdges :many
select coalesce(from_component_id::text, '')::text as from_id, to_component_id::text as to_id from sbom_edges where sbom_id = sqlc.arg(sbom_id);

-- name: SBOMComponentForPackage :one
select b.id::text as sbom_id, b.has_graph, c.id::text as component_id, sc.scope
from sboms b join sbom_components sc on sc.tenant_id = b.tenant_id and sc.sbom_id = b.id
join components c on c.tenant_id = sc.tenant_id and c.id = sc.component_id
where b.service_id = sqlc.arg(service_id) and (c.purl = sqlc.arg(purl)::text or (lower(c.name) = lower(sqlc.arg(name)::text) and ltrim(coalesce(c.version, ''), 'vV') = ltrim(sqlc.arg(version)::text, 'vV')))
order by b.received_at desc, (c.purl = sqlc.arg(purl)::text) desc limit 1;

-- name: ComponentNames :many
select id::text as id, name, coalesce(version, '')::text as version from components where id = any(sqlc.arg(ids)::uuid[]);

-- name: FindingComponentPURL :one
select c.purl from findings f join components c on c.tenant_id = f.tenant_id and c.id = f.component_id where f.id = sqlc.arg(id);
