-- name: ImpactScope :one
with scope as (
	select sqlc.arg(unit_id)::uuid as id where sqlc.arg(only_this_unit)::boolean
	union select s from org_subtree(sqlc.arg(unit_id)::uuid) s where not sqlc.arg(only_this_unit)::boolean
), role as (
	select coalesce(permissions && array['*', 'element.read', 'element.write'], false) as reads,
	       coalesce(permissions && array['*', 'element.write'], false) as writes
	from roles where id = sqlc.arg(role_id)::uuid
)
select count(*) as elements,
       count(*) filter (where sqlc.narg(member_id)::uuid is not null and (select reads from role)
         and not (e.unit_id = any(perimeter_units(sqlc.narg(member_id)::uuid, 'element.read')))) as new_read,
       count(*) filter (where sqlc.narg(member_id)::uuid is not null and (select writes from role)
         and not (e.unit_id = any(perimeter_units(sqlc.narg(member_id)::uuid, 'element.write')))) as new_write
from elements e where e.deleted_at is null and e.unit_id in (select id from scope);

-- name: ImpactPeople :one
select (case
	when sqlc.narg(member_id)::uuid is not null then 1
	when sqlc.narg(group_id)::uuid is not null then (select count(*) from members m where m.status = 'active' and sqlc.narg(group_id)::uuid in (select member_groups(m.id)))
	else (select count(distinct um.member_id) from unit_members um
	      where (um.unit_id = sqlc.narg(holder_unit_id)::uuid or (sqlc.arg(include_sub)::boolean and um.unit_id in (select org_subtree(sqlc.narg(holder_unit_id)::uuid))))
	        and (um.valid_to is null or um.valid_to > now()))
end)::bigint as people;
