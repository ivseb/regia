-- I nodi del grafo si leggono in due modi (tutti, oppure solo quelli indicati) con lo stesso elenco di colonne:
-- sqlc non compone frammenti.

-- name: GraphNodes :many
select e.id, coalesce(e.ref, '')::text as ref, e.title, t.key as type_key, t.name as type_name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(a.code, c.code) as code, coalesce(a.criticality, c.criticality) as criticality, coalesce(a.supports_critical_function, false)::boolean as dora, a.time_rating,
       a.owner_team_id as team_id, tm.name as team, case when t.key = 'capability' then e.parent_id end as parent_id,
       case when true then (select to_char(min(coalesce(tc.end_of_support, tc.end_of_life)), 'YYYY-MM-DD') from application_technologies at
        join technologies tc on tc.tenant_id = at.tenant_id and tc.id = at.technology_id where at.application_id = e.id) end as end_of_support
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join ext_capability c on c.tenant_id = e.tenant_id and c.element_id = e.id
left join org_units tm on tm.tenant_id = a.tenant_id and tm.id = a.owner_team_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and t.key = any(sqlc.arg(node_types)::text[])
order by t.key, e.title;

-- name: GraphNodesByIDs :many
select e.id, coalesce(e.ref, '')::text as ref, e.title, t.key as type_key, t.name as type_name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       coalesce(a.code, c.code) as code, coalesce(a.criticality, c.criticality) as criticality, coalesce(a.supports_critical_function, false)::boolean as dora, a.time_rating,
       a.owner_team_id as team_id, tm.name as team, case when t.key = 'capability' then e.parent_id end as parent_id,
       case when true then (select to_char(min(coalesce(tc.end_of_support, tc.end_of_life)), 'YYYY-MM-DD') from application_technologies at
        join technologies tc on tc.tenant_id = at.tenant_id and tc.id = at.technology_id where at.application_id = e.id) end as end_of_support
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join ext_capability c on c.tenant_id = e.tenant_id and c.element_id = e.id
left join org_units tm on tm.tenant_id = a.tenant_id and tm.id = a.owner_team_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and t.key = any(sqlc.arg(node_types)::text[])
and e.id = any(sqlc.arg(ids)::uuid[]) order by t.key, e.title;

-- name: GraphEdges :many
select r.id, rt.key, r.source_id, r.target_id, r.attrs from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category is not null
where r.source_id = any(sqlc.arg(node_ids)::uuid[]) and r.target_id = any(sqlc.arg(node_ids)::uuid[]);

-- name: GraphEdgeTypes :many
select key, outward_name, inward_name, ea_category::text as category, impact_direction from relation_types
where ea_category is not null order by ea_category, outward_name;

-- name: GraphNodeTypes :many
select key, name from element_types where key = any(sqlc.arg(node_types)::text[]) order by name;

-- name: GraphTeams :many
select id, name from org_units where kind = 'team' and not archived order by name;
