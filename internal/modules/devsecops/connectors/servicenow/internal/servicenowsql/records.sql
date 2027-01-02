-- name: Incidents :many
-- Filtri facoltativi: un parametro nullo non filtra. Proposals ed Excluded usano la condizione delle proposte
-- (incidente non ancora di Regia, non annullato, con applicazione associata) su un'integrazione attiva.
select x.id, x.integration_id, x.sys_id, x.number, x.priority, x.state, x.opened_at, x.resolved_at, x.short_description, x.url,
  coalesce(r.name, '')::text as service, a.id as app_id, a.ref as app_key, a.title as app_title, x.dora_status,
  coalesce(i.config->>'dora_mode', 'confirm')::text as dora_mode,
  ri.id as regia_id, ri.ref as regia_key, ri.title as regia_title, x.updated_at
from servicenow_incidents x
join integrations i on i.tenant_id = x.tenant_id and i.id = x.integration_id
left join connector_repositories r on r.tenant_id = x.tenant_id and r.id = x.repository_id
left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join elements ri on ri.tenant_id = x.tenant_id and ri.id = x.regia_incident_element_id and ri.deleted_at is null and (ri.confidential_root_id is null or conf_viewer_ok(ri.confidential_root_id))
left join spaces sri on sri.tenant_id = ri.tenant_id and sri.id = ri.space_id
where (sqlc.narg(integration_id)::uuid is null or x.integration_id = sqlc.narg(integration_id))
  and (sqlc.narg(application_id)::uuid is null or x.application_element_id = sqlc.narg(application_id))
  -- Di un'applicazione riservata non si dicono nemmeno gli incidenti e i change letti fuori, per chi non la vede.
  and not exists (select 1 from elements hx where hx.tenant_id = x.tenant_id and hx.id = x.application_element_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and (not sqlc.arg(proposals)::bool or (x.regia_incident_element_id is null and x.state <> '8' and x.application_element_id is not null and x.dora_status <> 'excluded' and i.active))
  and (not sqlc.arg(excluded)::bool or (x.regia_incident_element_id is null and x.state <> '8' and x.application_element_id is not null and x.dora_status = 'excluded' and i.active))
order by x.opened_at desc, x.number, x.id limit sqlc.arg(row_limit)::int offset sqlc.arg(row_offset)::int;

-- name: CountIncidents :one
-- Quanti sono in tutto con gli stessi filtri dell'elenco.
select count(*) from servicenow_incidents x
join integrations i on i.tenant_id = x.tenant_id and i.id = x.integration_id
where (sqlc.narg(integration_id)::uuid is null or x.integration_id = sqlc.narg(integration_id))
  and (sqlc.narg(application_id)::uuid is null or x.application_element_id = sqlc.narg(application_id))
  -- Di un'applicazione riservata non si dicono nemmeno gli incidenti e i change letti fuori, per chi non la vede.
  and not exists (select 1 from elements hx where hx.tenant_id = x.tenant_id and hx.id = x.application_element_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and (not sqlc.arg(proposals)::bool or (x.regia_incident_element_id is null and x.state <> '8' and x.application_element_id is not null and x.dora_status <> 'excluded' and i.active))
  and (not sqlc.arg(excluded)::bool or (x.regia_incident_element_id is null and x.state <> '8' and x.application_element_id is not null and x.dora_status = 'excluded' and i.active));

-- name: IncidentByID :many
select x.id, x.integration_id, x.sys_id, x.number, x.priority, x.state, x.opened_at, x.resolved_at, x.short_description, x.url,
  coalesce(r.name, '')::text as service, a.id as app_id, a.ref as app_key, a.title as app_title, x.dora_status,
  coalesce(i.config->>'dora_mode', 'confirm')::text as dora_mode,
  ri.id as regia_id, ri.ref as regia_key, ri.title as regia_title, x.updated_at
from servicenow_incidents x
join integrations i on i.tenant_id = x.tenant_id and i.id = x.integration_id
left join connector_repositories r on r.tenant_id = x.tenant_id and r.id = x.repository_id
left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join elements ri on ri.tenant_id = x.tenant_id and ri.id = x.regia_incident_element_id and ri.deleted_at is null
left join spaces sri on sri.tenant_id = ri.tenant_id and sri.id = ri.space_id
where x.id = $1;

-- name: IncidentForUpdate :many
select x.id, x.integration_id, x.sys_id, x.number, x.priority, x.state, x.opened_at, x.resolved_at, x.short_description, x.url,
  coalesce(r.name, '')::text as service, a.id as app_id, a.ref as app_key, a.title as app_title, x.dora_status,
  coalesce(i.config->>'dora_mode', 'confirm')::text as dora_mode,
  ri.id as regia_id, ri.ref as regia_key, ri.title as regia_title, x.updated_at
from servicenow_incidents x
join integrations i on i.tenant_id = x.tenant_id and i.id = x.integration_id
left join connector_repositories r on r.tenant_id = x.tenant_id and r.id = x.repository_id
left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join elements ri on ri.tenant_id = x.tenant_id and ri.id = x.regia_incident_element_id and ri.deleted_at is null
left join spaces sri on sri.tenant_id = ri.tenant_id and sri.id = ri.space_id
where x.id = $1 for update of x;

-- name: DecideIncident :exec
update servicenow_incidents set dora_status = sqlc.arg(status)::text, decided_by = sqlc.arg(decided_by),
  decided_at = case when sqlc.arg(status)::text = 'pending' then null else now() end, updated_at = now() where id = sqlc.arg(id);

-- name: RegiaIncidentExists :one
select exists (select 1 from ext_incident i join elements e on e.tenant_id = i.tenant_id and e.id = i.element_id
  where i.element_id::text = $1 and e.deleted_at is null);

-- name: LinkIncident :exec
update servicenow_incidents set regia_incident_element_id = sqlc.arg(regia_incident_id), dora_status = 'counted', decided_by = sqlc.arg(decided_by),
  decided_at = now(), updated_at = now() where id = sqlc.arg(id);

-- name: Changes :many
select x.id, x.integration_id, x.sys_id, x.number, x.state, x.approval, x.type, x.planned_start, x.planned_end, x.actual_start, x.actual_end,
  x.short_description, x.url, coalesce(r.name, '')::text as service, a.id as app_id, a.ref as app_key, a.title as app_title,
  case when c.number is null then null else c.number end as regia_change, re.id as req_id, re.ref as req_key, re.title as req_title, x.updated_at
from servicenow_changes x
left join connector_repositories r on r.tenant_id = x.tenant_id and r.id = x.repository_id
left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join lateral (select c.number, c.request_element_id from changes c
  where c.tenant_id = x.tenant_id and (c.number = upper(x.number) or upper(x.number) = any(c.aliases)) limit 1) c on true
left join elements re on re.tenant_id = x.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
left join spaces sre on sre.tenant_id = re.tenant_id and sre.id = re.space_id
where (sqlc.narg(integration_id)::uuid is null or x.integration_id = sqlc.narg(integration_id))
  and (sqlc.narg(application_id)::uuid is null or x.application_element_id = sqlc.narg(application_id))
  -- Di un'applicazione riservata non si dicono nemmeno gli incidenti e i change letti fuori, per chi non la vede.
  and not exists (select 1 from elements hx where hx.tenant_id = x.tenant_id and hx.id = x.application_element_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
order by coalesce(x.planned_start, x.sys_updated_on) desc, x.number, x.id limit sqlc.arg(row_limit)::int offset sqlc.arg(row_offset)::int;

-- name: CountChanges :one
select count(*) from servicenow_changes x
where (sqlc.narg(integration_id)::uuid is null or x.integration_id = sqlc.narg(integration_id))
  and (sqlc.narg(application_id)::uuid is null or x.application_element_id = sqlc.narg(application_id))
  -- Di un'applicazione riservata non si dicono nemmeno gli incidenti e i change letti fuori, per chi non la vede.
  and not exists (select 1 from elements hx where hx.tenant_id = x.tenant_id and hx.id = x.application_element_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id));

-- name: ChangesByNumber :many
select x.id, x.integration_id, x.sys_id, x.number, x.state, x.approval, x.type, x.planned_start, x.planned_end, x.actual_start, x.actual_end,
  x.short_description, x.url, coalesce(r.name, '')::text as service, a.id as app_id, a.ref as app_key, a.title as app_title,
  case when c.number is null then null else c.number end as regia_change, re.id as req_id, re.ref as req_key, re.title as req_title, x.updated_at
from servicenow_changes x
left join connector_repositories r on r.tenant_id = x.tenant_id and r.id = x.repository_id
left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_element_id and a.deleted_at is null
left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join lateral (select c.number, c.request_element_id from changes c
  where c.tenant_id = x.tenant_id and (c.number = upper(x.number) or upper(x.number) = any(c.aliases)) limit 1) c on true
left join elements re on re.tenant_id = x.tenant_id and re.id = c.request_element_id and re.deleted_at is null
left join spaces sre on sre.tenant_id = re.tenant_id and sre.id = re.space_id
where upper(x.number) = any(sqlc.arg(numbers)::text[]) order by x.sys_updated_on desc limit 1;
