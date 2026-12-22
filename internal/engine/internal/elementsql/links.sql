-- name: GetLinkedParent :one
select e.id::text as id, coalesce(e.ref, '')::text as ref, e.title, t.key::text as type_key, t.name as type_name,
    coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id = @element_id::uuid and e.deleted_at is null;

-- name: ListLinkedChildren :many
select e.id::text as id, coalesce(e.ref, '')::text as ref, e.title, t.key::text as type_key, t.name as type_name,
    coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.parent_id = @element_id::uuid and e.deleted_at is null and not e.is_draft order by t.name, e.number limit 200;

-- name: ListLinkedRelations :many
select e.id::text as id, coalesce(e.ref, '')::text as ref, e.title, t.key::text as type_key, t.name as type_name,
    coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
    rt.outward_name::text as relation, r.id::text as relation_id, rt.key::text as relation_key, rt.is_system
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join relations r on r.tenant_id = e.tenant_id and r.target_id = e.id
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
where r.source_id = @element_id::uuid and e.deleted_at is null
union all
select e.id::text, coalesce(e.ref, '')::text, e.title, t.key::text, t.name, coalesce(o.name, '')::text, coalesce(o.category, '')::text,
    rt.inward_name::text, r.id::text, rt.key::text, rt.is_system
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join relations r on r.tenant_id = e.tenant_id and r.source_id = e.id
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
where r.target_id = @element_id::uuid and e.deleted_at is null
limit 200;

-- name: CountHiddenRelations :one
select count(*) from relations r
where (r.source_id = @element_id::uuid and not exists (select from elements e where e.id = r.target_id))
   or (r.target_id = @element_id::uuid and not exists (select from elements e where e.id = r.source_id));

-- name: InsertRelationType :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, directed, is_system)
    values (app_tenant(), @id::uuid, @key::text, @outward_name::text, @inward_name::text, @directed::boolean, false) on conflict do nothing;

-- name: ListAddableRelationTypes :many
select rt.id::text as id, rt.key::text as key, rt.outward_name, rt.inward_name, rt.directed, rt.is_system,
    coalesce((select array_agg(t.key) from element_types t where t.id = any(rt.source_type_ids)), '{}')::text[] as source_keys,
    coalesce((select array_agg(t.key) from element_types t where t.id = any(rt.target_type_ids)), '{}')::text[] as target_keys,
    (rt.source_type_ids is null)::boolean as any_source, (rt.target_type_ids is null)::boolean as any_target
from relation_types rt
where not rt.archived and (not rt.is_system or rt.key = @documents_key::text)
order by case rt.key when @relates_key::text then 0 when @blocks_key::text then 1 when @duplicates_key::text then 2 when @documents_key::text then 4 else 3 end, lower(rt.outward_name);

-- name: RelationExists :one
select exists (select 1 from relations where type_id = @type_id::uuid and source_id = @source_id::uuid and target_id = @target_id::uuid) as ok;

-- name: InsertRelation :execrows
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
    values (app_tenant(), @id::uuid, @type_id::uuid, @source_id::uuid, @target_id::uuid, sqlc.narg(created_by)::uuid) on conflict do nothing;

-- name: LockRelationOfElement :one
select rt.key::text as key, rt.is_system, r.source_id::text as source_id, r.target_id::text as target_id
from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
where r.id = @relation_id::uuid and (r.source_id = @element_id::uuid or r.target_id = @element_id::uuid) for update of r;

-- name: DeleteRelation :exec
delete from relations where id = @relation_id::uuid;
