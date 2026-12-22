-- name: TenantTimezone :one
select coalesce((select default_timezone from tenants where id = app_tenant()), 'Europe/Rome')::text;

-- name: SprintClock :one
select goal, started_at, closed_at, committed, committed_unit, carried_over::text[] as carried_over
from ext_sprint where element_id = sqlc.arg(element_id);

-- name: BurndownItems :many
select e.id, case when true then r.created_at end as added, case when jsonb_typeof(e.fields->'punti') = 'number' then (e.fields->>'punti')::float8 end as points,
       coalesce(o.category, '')::text as category
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where r.target_id = sqlc.arg(sprint_id)
union all
select e.id, null, case when jsonb_typeof(e.fields->'punti') = 'number' then (e.fields->>'punti')::float8 end,
       coalesce(o.category, '')::text
from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id = any(sqlc.arg(carried)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: BurndownStateEvents :many
select a.element_id, a.created_at, coalesce(fo.category, '')::text as from_category, coalesce(tob.category, '')::text as to_category
from activities a
join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = a.tenant_id and e.id = a.element_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join lateral (select category from options o where o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id
                   and lower(o.name) = lower(a.removed->>'name') limit 1) fo on true
left join lateral (select category from options o where o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id
                   and lower(o.name) = lower(a.added->>'name') limit 1) tob on true
where a.element_id = any(sqlc.arg(ids)::uuid[]) and a.kind = 'state'
order by a.created_at, a.id;
