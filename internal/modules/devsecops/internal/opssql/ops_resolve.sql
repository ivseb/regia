-- name: FindingForFix :one
select f.id, coalesce(f.service_id::text, '')::text as service_id, f.cve, coalesce(f.package, '')::text as package, f.stage from findings f where f.id::text = $1;

-- name: ServiceForOps :one
select id, name, coalesce(repository, '') as repository, coalesce(provider, '') as provider, application_element_id, (archived_at is not null)::bool as archived
from services where id::text = sqlc.arg(ref)::text or lower(name) = lower(sqlc.arg(ref)::text) order by id::text = sqlc.arg(ref)::text desc limit 1;

-- name: ApplicationTeamMember :one
select exists (select 1 from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
  where a.element_id = sqlc.arg(app_id)::uuid and (t.manager_id = sqlc.arg(member_id)::uuid or exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id
    and tm.member_id = sqlc.arg(member_id)::uuid and (tm.valid_to is null or tm.valid_to >= current_date))));

-- name: ApplicationTeamLead :one
select exists (select 1 from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
  where a.element_id = sqlc.arg(app_id)::uuid and t.manager_id = sqlc.arg(member_id)::uuid);

-- name: EnvironmentForOps :one
select id, name, is_production from environments where id::text = sqlc.arg(ref)::text or lower(name) = lower(sqlc.arg(ref)::text)
order by id::text = sqlc.arg(ref)::text desc limit 1;

-- name: TemporaryEnvironmentVersion :one
select coalesce((select d.version from environments e join deployments_live d on d.tenant_id = e.tenant_id and d.environment_id = e.id
  where e.id::text = sqlc.arg(environment_id)::text and e.temporary and d.service_id::text = sqlc.arg(service_id)::text order by d.started_at desc limit 1), '')::text;

-- name: RunningVersionForRebuild :one
-- La sottoquery «run» ripete envRunningSQL (vulnview.go) con la condizione sul servizio.
select coalesce((select run.version from (select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
    d.version, d.started_at, d.release_id
  from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
  where d.service_id is not null and d.status in ('succeeded', 'running') and not e.ignored and not e.temporary and d.service_id = sqlc.arg(service_id)::uuid
  order by d.service_id, d.environment_id, d.started_at desc) run order by run.is_production desc, run.started_at limit 1), '')::text;

-- name: OpenDependencyUpdate :one
select id, ref from dependency_updates where id::text = sqlc.arg(update_id)::text and service_id = sqlc.arg(service_id)::uuid and closed_at is null;

-- name: BranchForOps :one
select ref, commit, state, kind, coalesce(number, 0)::int as pull from branches where service_id = sqlc.arg(service_id)::uuid and ref = sqlc.arg(ref);

-- name: CommitChecksPassed :one
select coalesce(bool_and(c.verdict = 'passed'), false)::bool from check_runs c where c.service_id = sqlc.arg(service_id)::uuid and sqlc.arg(commit)::text <> ''
  and lower(left(c.commit, least(length(c.commit), length(sqlc.arg(commit)::text)))) = lower(left(sqlc.arg(commit)::text, least(length(c.commit), length(sqlc.arg(commit)::text))));

-- name: DependencyUpdateForOps :one
select id, service_id, ref, state, (closed_at is not null)::bool as closed from dependency_updates where id::text = $1;

-- name: ServiceNameMatches :one
select exists (select 1 from services where id::text = sqlc.arg(service_id)::text and lower(name) = lower(sqlc.arg(name)::text));

-- name: OpsReady :many
select sv.id, a.kind, a.engine,
  exists (select 1 from ext_application x join org_units t on t.tenant_id = x.tenant_id and t.id = x.owner_team_id
    where x.element_id = sv.application_element_id and t.manager_id = sqlc.narg(member_id)::uuid) as lead,
  exists (select 1 from ext_application x join unit_members tm on tm.tenant_id = x.tenant_id and tm.unit_id = x.owner_team_id
    where x.element_id = sv.application_element_id and tm.member_id = sqlc.narg(member_id)::uuid and (tm.valid_to is null or tm.valid_to >= current_date)) as member
from services sv join lateral (
  select distinct on (a.kind) a.* from ops_actions a where a.enabled and (coalesce(sv.provider, '') in ('', 'other') or a.engine in (sv.provider, 'simulated'))
  order by a.kind, (a.engine = sv.provider) desc nulls last, a.created_at) a on true
left join integrations i on i.tenant_id = a.tenant_id and i.id = a.integration_id
left join ops_file_states fs on fs.action_id = a.id and fs.service_id = sv.id
where sv.archived_at is null and coalesce(sv.repository, '') <> '' and not exists (select 1 from elements ap where ap.tenant_id = sv.tenant_id and ap.id = sv.application_element_id and ap.confidential_root_id is not null and not conf_viewer_ok(ap.confidential_root_id)) and (a.trigger_secret_enc is not null or coalesce(coalesce(i.config->>'actions_installation_id', '') <> '', false))
  and exists (select 1 from ops_action_shas s where s.action_id = a.id and (coalesce(fs.sha, '') = '' or s.sha = fs.sha)) and coalesce(fs.error, '') <> sqlc.arg(file_missing)::text
order by sv.id, a.kind;
