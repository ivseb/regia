-- name: ListMappings :many
select m.id, (ff.key || ':' || rf.ref)::text as "from", rf.id as from_id, rf.title as from_title,
  (ft.key || ':' || rt.ref)::text as "to", rt.id as to_id, rt.title as to_title,
  m.relation, coalesce(m.source, '')::text as source, (m.owner_tenant_id is null)::boolean as system
from requirement_mappings m
join requirements rf on rf.id = m.from_requirement_id
join framework_versions vf on vf.id = rf.version_id and vf.status = 'published'
join frameworks ff on ff.id = vf.framework_id
join requirements rt on rt.id = m.to_requirement_id
join framework_versions vt on vt.id = rt.version_id and vt.status = 'published'
join frameworks ft on ft.id = vt.framework_id
where sqlc.arg(framework)::text = '' or ff.key = sqlc.arg(framework) or ft.key = sqlc.arg(framework)
order by ff.key, rf.ordinal, ft.key, rt.ordinal;

-- name: MappingExists :one
select exists (select 1 from requirement_mappings where
  (from_requirement_id = sqlc.arg(from_id) and to_requirement_id = sqlc.arg(to_id))
  or (from_requirement_id = sqlc.arg(to_id) and to_requirement_id = sqlc.arg(from_id)));

-- name: InsertMapping :exec
insert into requirement_mappings (id, owner_tenant_id, from_requirement_id, to_requirement_id, relation, source)
values (sqlc.arg(id), app_tenant(), sqlc.arg(from_id), sqlc.arg(to_id), sqlc.arg(relation), sqlc.narg(source));

-- name: DeleteMapping :execrows
delete from requirement_mappings where id = sqlc.arg(id) and owner_tenant_id = app_tenant();
