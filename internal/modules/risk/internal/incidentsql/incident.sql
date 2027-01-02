-- name: GetIncident :one
select x.element_id::text as id, e.ref::text as key, e.title, e.body_text, coalesce(o.name, '') as phase, coalesce(o.category, '') as phase_cat,
       x.detected_at, x.classified_at, x.contained_at, x.resolved_at, x.is_major as major, x.classification,
       x.clients_affected, x.clients_affected_pct, x.downtime_minutes, x.data_loss, x.economic_impact_cents, x.member_states,
       x.reputational, x.recurring, x.cause, x.postmortem, x.postmortem_at, m.display_name as postmortem_by
from ext_incident x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.postmortem_by
where x.element_id = sqlc.arg(id);

-- name: LockIncident :one
select x.element_id::text as id, e.ref::text as key, e.title, e.body_text, coalesce(o.name, '') as phase, coalesce(o.category, '') as phase_cat,
       x.detected_at, x.classified_at, x.contained_at, x.resolved_at, x.is_major as major, x.classification,
       x.clients_affected, x.clients_affected_pct, x.downtime_minutes, x.data_loss, x.economic_impact_cents, x.member_states,
       x.reputational, x.recurring, x.cause, x.postmortem, x.postmortem_at, m.display_name as postmortem_by
from ext_incident x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.postmortem_by
where x.element_id = sqlc.arg(id)
for update of x;

-- name: ListIncidents :many
select x.element_id::text as id, e.ref::text as key, e.title, e.body_text, coalesce(o.name, '') as phase, coalesce(o.category, '') as phase_cat,
       x.detected_at, x.classified_at, x.contained_at, x.resolved_at, x.is_major as major, x.classification,
       x.clients_affected, x.clients_affected_pct, x.downtime_minutes, x.data_loss, x.economic_impact_cents, x.member_states,
       x.reputational, x.recurring, x.cause, x.postmortem, x.postmortem_at, m.display_name as postmortem_by
from ext_incident x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.postmortem_by
where (sqlc.arg(q)::text = '' or e.title ilike '%' || sqlc.arg(q)::text || '%' or (e.ref) ilike sqlc.arg(q)::text)
  and (not sqlc.arg(open_only)::bool or coalesce(o.category, '') not in ('done', 'cancelled')) and (not sqlc.arg(major_only)::bool or x.is_major)
  and (sqlc.arg(sees_all)::bool or element_involved(e.id, sqlc.narg(member)::uuid))
order by x.detected_at desc, e.id limit sqlc.arg(max_rows)::int;

-- name: InsertIncident :exec
insert into ext_incident (tenant_id, element_id, detected_at) values (app_tenant(), sqlc.arg(id), sqlc.arg(detected_at));

-- name: UpdateIncidentFields :exec
update ext_incident set
	detected_at = coalesce(sqlc.narg(detected_at), detected_at),
	contained_at = case when sqlc.arg(set_contained)::bool then sqlc.narg(contained_at) else contained_at end,
	resolved_at = case when sqlc.arg(set_resolved)::bool then sqlc.narg(resolved_at) else resolved_at end,
	clients_affected = case when 'clients_affected' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(clients_affected), clients_affected) end,
	clients_affected_pct = case when 'clients_affected_pct' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(clients_pct), clients_affected_pct) end,
	downtime_minutes = case when 'downtime_minutes' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(downtime_minutes), downtime_minutes) end,
	data_loss = coalesce(sqlc.narg(data_loss), data_loss),
	economic_impact_cents = case when 'economic_impact_cents' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(economic_cents), economic_impact_cents) end,
	member_states = case when 'member_states' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(member_states), member_states) end,
	reputational = coalesce(sqlc.narg(reputational), reputational), recurring = coalesce(sqlc.narg(recurring), recurring),
	cause = case when sqlc.arg(set_cause)::bool then nullif(sqlc.arg(cause)::text, '') else cause end
where element_id = sqlc.arg(id);

-- name: ClearCauseProvider :exec
update ext_incident set cause_provider_id = null where element_id = sqlc.arg(id);

-- name: SetCauseProvider :exec
update ext_incident set cause_provider_id = sqlc.arg(provider_id), cause = 'provider' where element_id = sqlc.arg(id);

-- name: MarkContained :exec
update ext_incident set contained_at = coalesce(contained_at, sqlc.arg(at)) where element_id = sqlc.arg(id);

-- name: MarkResolved :exec
update ext_incident set resolved_at = coalesce(resolved_at, sqlc.arg(at)) where element_id = sqlc.arg(id);

-- name: SaveClassification :exec
update ext_incident set classification = sqlc.arg(classification), is_major = sqlc.arg(major), classified_at = coalesce(classified_at, sqlc.arg(at))
where element_id = sqlc.arg(id);

-- name: SavePostmortem :exec
update ext_incident set postmortem = sqlc.arg(postmortem), postmortem_at = now(), postmortem_by = sqlc.narg(by) where element_id = sqlc.arg(id);

-- name: CauseProvider :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, t.name as type_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_cat,
	coalesce((select a.supports_critical_function from ext_application a where a.tenant_id = e.tenant_id and a.element_id = e.id), false)::bool as critical
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join ext_incident x on x.tenant_id = e.tenant_id and x.cause_provider_id = e.id
where x.element_id = sqlc.arg(incident_id) and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: HasDetectedEvent :one
select exists (select 1 from incident_events where incident_id = sqlc.arg(incident_id) and kind = 'detected');

-- name: InsertEvent :exec
insert into incident_events (tenant_id, id, incident_id, at, kind, text, system, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(incident_id), sqlc.arg(at), sqlc.arg(kind), sqlc.arg(text), sqlc.arg(system), sqlc.narg(created_by));

-- name: IncidentEvents :many
select v.id::text as id, v.at, v.kind, v.text, v.system, m.display_name as created_by from incident_events v
left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by
where v.incident_id = sqlc.arg(incident_id) order by v.at, v.created_at;
