-- name: OpenRequestIDs :many
select e.id::text as id
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
where e.deleted_at is null and not e.is_draft and e.resolved_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: ChartRequests :many
-- Una riga per richiesta e gruppo: una richiesta che tocca più team compare una volta per team.
select e.id::text as id, e.ref::text as ref, e.title, coalesce(o.name, '')::text as phase,
       coalesce(d.requesting_unit_id::text, '')::text as unit_id, coalesce(u.name, '')::text as unit_name,
       coalesce(tm.id::text, '')::text as team_id, coalesce(tm.name, '')::text as team_name,
       to_char(e.created_at at time zone sqlc.arg(timezone)::text, 'YYYY-MM')::text as month,
       coalesce(d.estimate_high_cents, 0)::bigint as budget_cents,
       greatest(floor(extract(epoch from (now() - e.created_at)) / 86400), 0)::int as age_days
from elements e
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
left join lateral (
    select distinct x.team_id from scope_impacts x
    where sqlc.arg(with_teams)::boolean and x.tenant_id = e.tenant_id and x.request_id = e.id and x.team_id is not null
) touched on true
left join org_units tm on tm.tenant_id = e.tenant_id and tm.id = touched.team_id
where e.id = any(sqlc.arg(ids)::text[]::uuid[])
order by e.created_at, e.id, team_name;
