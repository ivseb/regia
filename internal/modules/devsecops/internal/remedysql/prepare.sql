-- name: PrepareIntegrations :many
select i.id, i.kind, i.name, coalesce(p.name, '')::text as profile_name,
	(coalesce(pv.definition->'release'->'sbom'->>'asset', '') <> '')::bool as reads_sbom,
	(coalesce(pv.definition->'release'->'vulnerabilities'->>'asset', '') <> '')::bool as reads_vulnerabilities
from integrations i
left join pipeline_profiles p on p.tenant_id = i.tenant_id and p.id::text = nullif(i.config->>'profile_id', '')
left join pipeline_profile_versions pv on pv.tenant_id = p.tenant_id and pv.profile_id = p.id and pv.version = p.current_version
where i.active and i.kind in ('github', 'gitea', 'gitlab') order by i.kind, lower(i.name);

-- name: PrepareServices :many
with apps as (
	select ae.id, ae.ref, ae.title, a.owner_team_id, a.criticality from elements ae
	join spaces asp on asp.tenant_id = ae.tenant_id and asp.id = ae.space_id
	left join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id
	where ae.deleted_at is null and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id)) and exists (select 1 from services s where s.tenant_id = ae.tenant_id and s.application_element_id = ae.id and s.archived_at is null)
	  and (sqlc.arg(team)::text = '' or (sqlc.arg(team)::text = 'none' and a.owner_team_id is null) or a.owner_team_id::text = sqlc.arg(team)::text)
	order by lower(ae.title), ae.id)
select ap.id as app_id, ap.ref::text as app_ref, ap.title as app_title, t.id as team_id, t.name as team_name, ap.criticality,
	sv.id as service_id, sv.name as service_name, coalesce(sv.repository, '')::text as repository, coalesce(sv.provider, '')::text as provider,
	case when true then cr.integration_id end as integration_id, coalesce(cr.full_name, '')::text as connector_repo, coalesce(cr.mapping_status, '')::text as mapping_status
from apps ap
join services sv on sv.application_element_id = ap.id and sv.archived_at is null
left join org_units t on t.id = ap.owner_team_id
left join lateral (select r.integration_id, r.full_name, r.mapping_status from connector_repositories r
	join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active and i.kind in ('github', 'gitea', 'gitlab')
	where r.missing_since is null and (lower(r.full_name) = lower(coalesce(sv.repository, '')) or lower(r.service_name) = lower(sv.name))
	order by (r.mapping_status = 'confirmed') desc, r.last_synced_at desc nulls last limit 1) cr on true
order by lower(ap.title), ap.id, lower(sv.name);

-- name: PrepareScanFacts :many
select sv.id,
	case when true then (select max(r.released_at) from releases r where r.tenant_id = sv.tenant_id and r.service_id = sv.id) end as last_release,
	exists (select 1 from releases r join sboms b on b.tenant_id = r.tenant_id and b.service_id = r.service_id and lower(b.version) = lower(r.version)
		where r.tenant_id = sv.tenant_id and r.service_id = sv.id) as has_sbom,
	exists (select 1 from releases r join vuln_reports vr on vr.tenant_id = r.tenant_id and vr.service_id = r.service_id and lower(vr.version) = lower(r.version)
		where r.tenant_id = sv.tenant_id and r.service_id = sv.id) as has_report,
	case when true then (select max(vr.scanned_at) from vuln_reports vr where vr.tenant_id = sv.tenant_id and vr.service_id = sv.id) end as last_scan,
	case when true then (select max(vr.scanned_at) from vuln_reports vr where vr.tenant_id = sv.tenant_id and vr.service_id = sv.id
		and not exists (select 1 from releases r where r.tenant_id = vr.tenant_id and r.service_id = vr.service_id and lower(r.version) = lower(vr.version)
			and vr.scanned_at < r.released_at + make_interval(hours => sqlc.arg(gap_hours)::int))) end as last_periodic
from services sv where sv.id = any(sqlc.arg(service_ids)::uuid[]);

-- name: PrepareActions :many
select a.id, a.kind, a.engine, (a.trigger_secret_enc is not null or coalesce(coalesce(i.config->>'actions_installation_id', '') <> '', false))::bool as has_trigger,
	coalesce((select array_agg(s.sha) from ops_action_shas s where s.tenant_id = a.tenant_id and s.action_id = a.id), '{}')::text[] as approved
from ops_actions a left join integrations i on i.tenant_id = a.tenant_id and i.id = a.integration_id
where a.enabled order by a.created_at;

-- name: PrepareFileStates :many
select action_id, service_id, sha from ops_file_states where service_id = any(sqlc.arg(service_ids)::uuid[]);

-- name: PrepareLocks :many
select distinct fa.service_id, c.package
from fix_attempts fa join fix_attempt_changes c on c.tenant_id = fa.tenant_id and c.attempt_id = fa.id and c.strategy <> 'undeclared' and c.layer = 'app'
where fa.status in ('proposed','ready','merged') and fa.service_id = any(sqlc.arg(service_ids)::uuid[]);

-- name: PrepareRepoConfigs :many
select service_id, content, found, read_at from renovate_repo_configs where service_id = any(sqlc.arg(service_ids)::uuid[]);

-- name: PrepareDependabot :many
select distinct service_id from dependency_updates where engine = sqlc.arg(engine)::text and service_id = any(sqlc.arg(service_ids)::uuid[]);

-- name: PrepareTeams :many
select id, name from org_units where kind = 'team' and not archived order by lower(name);
