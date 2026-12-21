-- name: AssetCritical :one
select exists (select 1 from relations r
	join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(impacts)
	join relations c on c.tenant_id = r.tenant_id and c.source_id = r.target_id
	join relation_types ct on ct.tenant_id = c.tenant_id and ct.id = c.type_id and ct.key in ('composed_of', 'uses')
	join ext_application a on a.tenant_id = c.tenant_id and a.element_id = c.target_id and a.supports_critical_function
	where r.source_id = sqlc.arg(incident_id));

-- name: MaxCriticality :one
select a.criticality from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(impacts)
join ext_application a on a.tenant_id = r.tenant_id and a.element_id = r.target_id
where r.source_id = sqlc.arg(incident_id) and a.criticality is not null
order by array_position(array['low','medium','high','critical'], a.criticality) desc limit 1;

-- name: IncidentCounters :one
select
	(select count(*) from regulatory_notifications where incident_element_id = sqlc.arg(incident_id) and status in ('pending', 'draft'))::int as open_notifications,
	(select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(corrective)
	   join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) where r.target_id = sqlc.arg(incident_id))::int as actions,
	(select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(corrective)
	   join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	   left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	   where r.target_id = sqlc.arg(incident_id) and coalesce(o.category, '') not in ('done', 'cancelled'))::int as open_actions;

-- name: TeamSpace :one
select s.key from org_units t join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id
where t.kind = 'team' and t.id::text = sqlc.arg(team_id);

-- name: SetElementDue :exec
update elements set due_at = sqlc.arg(due_at) where id = sqlc.arg(id);

-- name: CorrectiveActions :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, t.name as type_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_cat,
	coalesce((select a.supports_critical_function from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id), false)::bool as critical,
	m.display_name as assignee, e.due_at
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join relations r on r.tenant_id = e.tenant_id and r.source_id = e.id
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(corrective)
left join members m on m.tenant_id = e.tenant_id and m.id = e.assignee_id
where r.target_id = sqlc.arg(incident_id) and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))
order by e.created_at;

-- name: TenantProfile :one
select name, base_currency from tenants where id = app_tenant();

-- name: MemberEmail :one
select coalesce(m.email, '')::text from members m where m.id = sqlc.arg(id);
