-- name: TypeIDByKey :one
select id::text as id from element_types where key = @key::text;

-- name: TypeKeyExists :one
select exists (select 1 from element_types where key = @key::text) as ok;

-- name: ListEnumOptionNames :many
select name from options where option_set_id = @option_set_id::uuid and not archived order by ordinal;

-- name: ElementsForFacts :many
select e.id, coalesce(e.ref, '')::text as ref, e.title, t.key as type_key, t.name as type_name, s.key as space_key,
       coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id = any(sqlc.arg(ids)::uuid[]) and t.key = sqlc.arg(type_key)::text and e.deleted_at is null
order by e.number;
