-- name: TouchedUnits :one
select coalesce(array_agg(distinct s)::text[], '{}')::text[] from unnest(sqlc.arg(units)::uuid[]) u, org_subtree(u) s;

-- name: Perimeter :many
select m.id::text as member, p.perm::text as perm, u::text as unit from members m
cross join (values ('element.read'), ('element.write')) p(perm)
cross join lateral unnest(perimeter_units(m.id, p.perm)) u
where m.status = 'active' and u = any(sqlc.arg(touched)::uuid[]);

-- name: PreviewCounts :one
select count(*) as elements, (select count(*) from approval_steps st
  join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
  join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
  where st.decision = 'pending' and rq.status = 'pending' and e.unit_id = any(sqlc.arg(touched)::uuid[])) as open_steps
from elements where unit_id = any(sqlc.arg(touched)::uuid[]) and deleted_at is null;

-- name: PreviewNames :many
select id::text as id, display_name as name from members where id = any(sqlc.arg(ids)::uuid[])
union all select id::text, name from org_units where id = any(sqlc.arg(ids)::uuid[]);
