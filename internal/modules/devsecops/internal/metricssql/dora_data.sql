-- name: DoraApplications :many
select a.element_id, coalesce(a.owner_team_id::text, '')::text as team, (e.ref || ' ' || e.title)::text as name
from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id;

-- name: DoraAssetLinks :many
select r.source_id, r.target_id from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in (sqlc.arg(composed_of)::text, sqlc.arg(uses)::text)
join ext_logical_asset x on x.tenant_id = r.tenant_id and x.element_id = r.source_id;

-- Il candidato «commit» (ultima colonna): il primo committed_at di element_commits dello stesso servizio tra il deploy
-- di produzione precedente (escluso) e questo (incluso); approssima «primo commit → rilascio che lo contiene». Il deploy
-- precedente con la stessa versione si ignora: è il gemello di un rilascio registrato due volte.
-- name: DoraDeploys :many
select d.id, d.service_id, sv.name, coalesce(d.application_element_id, sv.application_element_id) as application_id,
	d.version, d.started_at, d.status, d.release_id, d.caused_incident_element_id, coalesce(d.source, '')::text as source,
	r.commit, case when true then coalesce(c.number, r.change_number) end as change_number, coalesce(r.pull_request, '')::text as pull_request, r.release_url,
	coalesce(c.title, '')::text as change_title, c.created_at as change_at, req.created_at as request_at,
	case when true then (select min(cr.at) from check_runs cr where cr.tenant_id = r.tenant_id and cr.service_id = r.service_id and cr.commit = r.commit) end as check_at,
	case when true then (select min(ec.committed_at) from element_commits ec where ec.tenant_id = d.tenant_id and ec.service_id = d.service_id
	   and ec.committed_at <= d.started_at
	   and ec.committed_at > coalesce((select max(p.started_at) from deployments p
	     join environments pe on pe.tenant_id = p.tenant_id and pe.id = p.environment_id and pe.is_production
	     where p.tenant_id = d.tenant_id and p.service_id = d.service_id and p.status <> 'running'
	       and p.started_at < d.started_at and lower(p.version) <> lower(d.version)), '-infinity'::timestamptz)) end as commit_at
from deployments d
join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production
join application_release_services sv on sv.tenant_id = d.tenant_id and sv.id = d.service_id
left join releases r on r.tenant_id = d.tenant_id and r.id = d.release_id
left join changes c on c.tenant_id = r.tenant_id and c.id = coalesce(d.change_id, r.change_id)
left join elements req on req.tenant_id = c.tenant_id and req.id = c.request_element_id
where d.service_id is not null and d.status <> 'running' and d.started_at >= sqlc.arg(from_at) and d.started_at < sqlc.arg(to_at)
  and (sqlc.narg(application_id)::uuid is null or coalesce(d.application_element_id, sv.application_element_id) = sqlc.narg(application_id)::uuid)
order by d.started_at, d.id;

-- name: DoraIncidents :many
select e.id, e.ref, e.title, i.detected_at, i.resolved_at,
	coalesce(array_agg(r.target_id::text) filter (where tt.key = sqlc.arg(app_type)::text), '{}')::text[] as apps,
	coalesce(array_agg(r.target_id::text) filter (where tt.key = sqlc.arg(asset_type)::text), '{}')::text[] as assets
from ext_incident i
join elements e on e.tenant_id = i.tenant_id and e.id = i.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join relation_types rt on rt.tenant_id = i.tenant_id and rt.key = sqlc.arg(rel_impacts)::text
join relations r on r.tenant_id = i.tenant_id and r.source_id = i.element_id and r.type_id = rt.id
join elements te on te.tenant_id = r.tenant_id and te.id = r.target_id and te.deleted_at is null and (te.confidential_root_id is null or conf_viewer_ok(te.confidential_root_id))
join element_types tt on tt.tenant_id = te.tenant_id and tt.id = te.type_id
where i.detected_at >= sqlc.arg(from_at) and i.detected_at < sqlc.arg(to_at)
group by 1, 2, 3, 4, 5 order by i.detected_at;

-- name: DoraExternalIncidents :many
select x.id, x.number, x.short_description, x.opened_at, x.resolved_at, x.application_element_id::text as application_id, x.url
from servicenow_incidents x
join integrations i on i.tenant_id = x.tenant_id and i.id = x.integration_id
where x.application_element_id is not null and x.regia_incident_element_id is null and x.state <> '8'
  and (x.dora_status = 'counted' or (x.dora_status = 'pending' and coalesce(i.config->>'dora_mode', 'confirm') = 'auto'))
  and x.opened_at >= sqlc.arg(from_at) and x.opened_at < sqlc.arg(to_at)
  and (sqlc.narg(application_id)::uuid is null or x.application_element_id = sqlc.narg(application_id)::uuid)
order by x.opened_at;
