-- name: ListDiagrams :many
select d.id, d.name, d.kind, d.description, d.version, d.layout, jsonb_array_length(coalesce(d.layout->'nodes', '[]')) as node_count,
	cm.display_name as created_by, um.display_name as updated_by, d.updated_at
from diagrams d
left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.created_by
left join members um on um.tenant_id = d.tenant_id and um.id = d.updated_by
order by lower(d.name);

-- name: DiagramByID :many
select d.id, d.name, d.kind, d.description, d.version, d.layout, jsonb_array_length(coalesce(d.layout->'nodes', '[]')) as node_count,
	cm.display_name as created_by, um.display_name as updated_by, d.updated_at
from diagrams d
left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.created_by
left join members um on um.tenant_id = d.tenant_id and um.id = d.updated_by
where d.id = $1;

-- name: DiagramsReferencing :many
select d.id, d.name, d.kind, d.description, d.version, d.layout, jsonb_array_length(coalesce(d.layout->'nodes', '[]')) as node_count,
	cm.display_name as created_by, um.display_name as updated_by, d.updated_at
from diagrams d
left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.created_by
left join members um on um.tenant_id = d.tenant_id and um.id = d.updated_by
where exists(select 1 from diagram_refs r where r.tenant_id = d.tenant_id and r.diagram_id = d.id and r.element_id = $1)
order by d.updated_at desc;

-- name: DiagramRevisions :many
select r.version, r.name, r.updated_at, m.display_name as updated_by from diagram_revisions r
left join members m on m.tenant_id = r.tenant_id and m.id = r.updated_by
where r.diagram_id = $1 order by r.version desc;

-- name: DiagramRefIDs :many
select element_id from diagram_refs where diagram_id = $1 order by element_id;

-- name: LockDiagramVersion :one
select version from diagrams where id = $1 for update;

-- name: LockDiagramVersionKind :one
select version, kind from diagrams where id = $1 for update;

-- name: LinkDiagramElement :exec
insert into diagram_refs (tenant_id, diagram_id, element_id) values (app_tenant(), $1, $2) on conflict do nothing;

-- name: UnlinkDiagramElement :exec
delete from diagram_refs where diagram_id = $1 and element_id = $2;

-- name: DiagramRevision :one
select name, kind, description, layout from diagram_revisions where diagram_id = $1 and version = $2;

-- name: CountLiveElements :one
select count(*) from elements where id = any(sqlc.arg(ids)::uuid[]) and deleted_at is null;

-- name: InsertDiagram :exec
insert into diagrams (tenant_id, id, space_id, name, kind, description, layout, created_by, updated_by)
select app_tenant(), sqlc.arg(id), s.id, sqlc.arg(name), sqlc.arg(kind), sqlc.arg(description), sqlc.arg(layout), sqlc.narg(member_id)::uuid, sqlc.narg(member_id)::uuid
from spaces s where s.key = sqlc.arg(space_key);

-- name: ArchiveDiagramRevision :exec
insert into diagram_revisions (tenant_id, diagram_id, version, name, kind, description, layout, updated_at, updated_by)
select tenant_id, id, version, name, kind, coalesce(description, ''), layout, updated_at, updated_by from diagrams where id = $1;

-- name: UpdateDiagram :exec
update diagrams set name = coalesce(sqlc.narg(name)::text, name), kind = coalesce(sqlc.narg(kind)::text, kind), description = coalesce(sqlc.narg(description)::text, description),
	layout = coalesce(sqlc.narg(layout)::jsonb, layout), version = version + 1, updated_by = sqlc.narg(member_id)::uuid, updated_at = now() where id = sqlc.arg(id);

-- name: DeleteDiagram :execrows
delete from diagrams where id = $1;
