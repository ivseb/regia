-- name: Impact :one
-- Un oggetto si conta una volta sola anche se più titolari guadagnano lo stesso perimetro. La stima riguarda la
-- copertura per unità, non le eccezioni su singole schede o spazi.
with scope as (
	select sqlc.arg(unit_id)::uuid as id where sqlc.arg(only_this_unit)::boolean
	union select s from org_subtree(sqlc.arg(unit_id)::uuid) s where not sqlc.arg(only_this_unit)::boolean
), people as materialized (
	select m.id, org_holds(m.id, 'element.read') as reads, org_holds(m.id, 'element.write') as writes,
	       perimeter_units(m.id, 'element.read') as readable, perimeter_units(m.id, 'element.write') as writable
	from members m where m.member_type = 'standard' and m.status = 'active' and (m.access_until is null or m.access_until > now())
	  and (assignment_held(sqlc.narg(member_id)::uuid, sqlc.narg(group_id)::uuid, sqlc.narg(holder_unit_id)::uuid, m.id)
	    or (sqlc.arg(include_sub)::boolean and sqlc.narg(holder_unit_id)::uuid in (select member_unit_tree_ids(m.id))))
), role as (
	select permissions && array['*', 'element.read', 'element.write'] as reads, permissions && array['*', 'element.write'] as writes
	from roles where id = sqlc.arg(role_id)::uuid
), coverage as materialized (
	select u.id,
	       r.reads and u.visibility <> 'open' and exists (select from people p where not p.reads and not u.id = any(p.readable)) as new_read,
	       r.writes and exists (select from people p where not p.writes and not u.id = any(p.writable)) as new_write
	from org_units u cross join role r where u.id in (select id from scope) and not u.archived
)
select count(*) as elements, count(*) filter (where c.new_read) as new_read, count(*) filter (where c.new_write) as new_write,
       (select count(*) from people)::bigint as people
from elements e join coverage c on c.id = e.unit_id where e.deleted_at is null;
