-- name: UnplacedQueue :many
select min(btrim(m.idp_department))::text as value, count(*)::int as people_count,
	(array_agg(m.display_name order by m.display_name))[1:5]::text[] as people
from members m where m.status = 'active' and m.member_type = 'standard'
and btrim(coalesce(m.idp_department, '')) <> '' and idp_match_unit(m.idp_department) is null
group by lower(btrim(m.idp_department)) order by 2 desc, 1 limit 500;

-- name: LocateCheck :one
select case when true then idp_match_unit(sqlc.arg(value)::text)::text end as matched,
	exists (select from org_units where id = sqlc.arg(unit_id)::uuid and not archived and kind <> 'supplier')::boolean as unit_ok;

-- name: AddUnitAlias :exec
update org_units set idp_aliases = array_append(idp_aliases, sqlc.arg(value)::text) where id = sqlc.arg(unit_id)::uuid;

-- name: MembersOfDepartment :many
select id::text from members where lower(btrim(idp_department)) = lower(sqlc.arg(value)::text);
