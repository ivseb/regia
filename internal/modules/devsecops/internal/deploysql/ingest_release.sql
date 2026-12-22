-- name: UpsertCheckRun :one
insert into check_runs (tenant_id, id, service_id, commit, ref, run_id, url, verdict, checks, at, target, pull_request,duration_ms)
values (app_tenant(), sqlc.arg(id), sqlc.arg(service_id), sqlc.arg(commit), sqlc.narg(ref), sqlc.arg(run_id), sqlc.narg(url), sqlc.arg(verdict), sqlc.arg(checks), sqlc.arg(at), sqlc.arg(target),
	nullif(sqlc.arg(pull_request)::int, 0), nullif(sqlc.arg(duration_ms)::bigint, 0))
on conflict (tenant_id, service_id, commit, run_id) do update set ref = excluded.ref, url = excluded.url, verdict = excluded.verdict,
duration_ms=coalesce(excluded.duration_ms,check_runs.duration_ms), checks = excluded.checks, at = excluded.at, target = excluded.target, pull_request = excluded.pull_request, received_at = now()
where excluded.at >= check_runs.at and
  (coalesce(excluded.duration_ms,check_runs.duration_ms),excluded.at,excluded.ref,excluded.url,excluded.verdict,excluded.checks,excluded.target,excluded.pull_request)
  is distinct from (check_runs.duration_ms,check_runs.at,check_runs.ref,check_runs.url,check_runs.verdict,check_runs.checks,check_runs.target,check_runs.pull_request)
returning id::text as id, (xmax = 0)::boolean as inserted;

-- name: CheckRunVerdict :one
select id::text as id, verdict from check_runs where service_id=sqlc.arg(service_id) and commit=sqlc.arg(commit) and run_id=sqlc.arg(run_id);

-- name: DeleteActiveCheckRun :exec
delete from check_runs_active where service_id = $1 and commit = $2 and run_id = $3;

-- name: ReleaseForIngest :one
select id::text as id, payload_sha256, (sqlc.narg(environment_id)::uuid is null and environment_id is not null)::boolean as known, (withdrawn_reason is not null)::boolean as voided from releases
where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)::text) and (sqlc.narg(environment_id)::uuid is null or environment_id = sqlc.narg(environment_id) or environment_id is null)
order by (environment_id is not distinct from sqlc.narg(environment_id)::uuid) desc, released_at desc, id limit 1;

-- name: ReleaseChangeRequest :one
select coalesce(c.number, '')::text as change, coalesce(e.ref, '')::text as request from releases r
left join changes c on c.tenant_id = r.tenant_id and c.id = r.change_id
left join elements e on e.tenant_id = c.tenant_id and e.id = c.request_element_id
left join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where r.id = $1;

-- name: ChangeNumberAndRequest :one
select c.number, coalesce(e.ref, '')::text as request from changes c
left join elements e on e.tenant_id = c.tenant_id and e.id = c.request_element_id
left join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where c.id = $1;

-- name: LatestCheckRunChecks :one
select checks from check_runs where service_id = $1 and commit = $2 order by at desc limit 1;

-- name: InsertRelease :exec
insert into releases (tenant_id, id, service_id, environment_id, version, commit, image, digest, change_id, change_number,
	requested_by, approved_by, approved_at, pull_request, release_url, released_at, cves_at_release, checks, checks_source, payload_sha256, received_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(service_id), sqlc.narg(environment_id), sqlc.arg(version), sqlc.narg(commit), sqlc.narg(image), sqlc.narg(digest), sqlc.narg(change_id), sqlc.narg(change_number),
	sqlc.narg(requested_by), sqlc.narg(approved_by), sqlc.narg(approved_at), sqlc.narg(pull_request), sqlc.narg(release_url), sqlc.arg(released_at), sqlc.narg(cves_at_release), sqlc.arg(checks), sqlc.narg(checks_source), sqlc.arg(payload_sha256), sqlc.narg(received_by));

-- name: UpdateRelease :exec
update releases set environment_id = sqlc.narg(environment_id), version = sqlc.arg(version), commit = sqlc.narg(commit), image = sqlc.narg(image), digest = sqlc.narg(digest), change_id = sqlc.narg(change_id), change_number = sqlc.narg(change_number),
	requested_by = sqlc.narg(requested_by), approved_by = sqlc.narg(approved_by), approved_at = sqlc.narg(approved_at), pull_request = sqlc.narg(pull_request), release_url = sqlc.narg(release_url), released_at = sqlc.arg(released_at),
	cves_at_release = sqlc.narg(cves_at_release), checks = sqlc.arg(checks), checks_source = sqlc.narg(checks_source), payload_sha256 = sqlc.arg(payload_sha256), received_by = sqlc.narg(received_by), updated_at = now()
where id = sqlc.arg(id) and service_id = sqlc.arg(service_id);

-- name: SetReleaseIncludedKeys :exec
update releases set included_keys = sqlc.narg(included_keys) where id = sqlc.arg(id);

-- name: ReopenRelease :exec
update releases set planned_for = coalesce(sqlc.narg(planned_for), planned_for), withdrawn_at = null, withdrawn_by = null, withdrawn_reason = null,
manual_by = case when withdrawn_reason is not null then null else manual_by end,
manual_at = case when withdrawn_reason is not null then null else manual_at end,
manual_reason = case when withdrawn_reason is not null then null else manual_reason end where id = sqlc.arg(id);

-- name: ReleasePlanChange :one
select r.change_id, c.request_element_id from releases r
left join changes c on c.tenant_id = r.tenant_id and c.id = r.change_id where r.id = $1;

-- name: UpsertReleaseDeployment :exec
insert into deployments (tenant_id, id, application_element_id, environment_id, version, status, started_at, finished_at,
	external_ref, service_id, digest, source, release_id, change_id, requested_by, approved_by, approved_at)
values (app_tenant(), sqlc.arg(id), sqlc.narg(application_id), sqlc.arg(environment_id), sqlc.arg(version), 'succeeded', sqlc.arg(at), sqlc.arg(at), sqlc.arg(external_ref), sqlc.arg(service_id), sqlc.narg(digest), 'release', sqlc.arg(release_id), sqlc.narg(change_id), sqlc.narg(requested_by), sqlc.narg(approved_by), sqlc.narg(approved_at))
on conflict (tenant_id, service_id, external_ref) where service_id is not null and external_ref is not null
do update set application_element_id = excluded.application_element_id, version = excluded.version, started_at = excluded.started_at,
finished_at = excluded.finished_at, digest = excluded.digest, change_id = excluded.change_id, requested_by = excluded.requested_by,
approved_by = excluded.approved_by, approved_at = excluded.approved_at;

-- name: ServiceReleaseKnown :one
select exists (select 1 from releases where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)::text));

-- name: UpsertDeploymentByRef :one
insert into deployments (tenant_id, id, application_element_id, environment_id, version, status, started_at, finished_at,
	external_ref, service_id, digest, source, change_id, requested_by, approved_by, approved_at,rework_for)
values (app_tenant(), sqlc.arg(id), sqlc.narg(application_id), sqlc.arg(environment_id), sqlc.arg(version), sqlc.arg(status), sqlc.arg(started_at), sqlc.narg(finished_at),
	sqlc.arg(external_ref), sqlc.arg(service_id), sqlc.narg(digest), sqlc.arg(source), sqlc.narg(change_id), sqlc.narg(requested_by), sqlc.narg(approved_by), sqlc.narg(approved_at), sqlc.narg(rework_for))
on conflict (tenant_id, service_id, external_ref) where service_id is not null and external_ref is not null
do update set status = excluded.status, environment_id = excluded.environment_id, version = excluded.version,
finished_at = coalesce(excluded.finished_at, deployments.finished_at), digest = coalesce(excluded.digest, deployments.digest), change_id = coalesce(excluded.change_id, deployments.change_id), requested_by = coalesce(excluded.requested_by, deployments.requested_by),
		approved_by = coalesce(excluded.approved_by, deployments.approved_by), approved_at = coalesce(excluded.approved_at, deployments.approved_at), rework_for=coalesce(excluded.rework_for,deployments.rework_for)
returning id::text as id, (xmax = 0)::boolean as inserted;

-- name: UpsertDeploymentByStart :one
insert into deployments (tenant_id, id, application_element_id, environment_id, version, status, started_at, finished_at,
	service_id, digest, source, change_id, requested_by, approved_by, approved_at,rework_for)
values (app_tenant(), sqlc.arg(id), sqlc.narg(application_id), sqlc.arg(environment_id), sqlc.arg(version), sqlc.arg(status), sqlc.arg(started_at), sqlc.narg(finished_at),
	sqlc.arg(service_id), sqlc.narg(digest), sqlc.arg(source), sqlc.narg(change_id), sqlc.narg(requested_by), sqlc.narg(approved_by), sqlc.narg(approved_at), sqlc.narg(rework_for))
on conflict (tenant_id, service_id, environment_id, version, started_at) where service_id is not null and external_ref is null
do update set status = excluded.status, finished_at = coalesce(excluded.finished_at, deployments.finished_at),
digest = coalesce(excluded.digest, deployments.digest), change_id = coalesce(excluded.change_id, deployments.change_id), requested_by = coalesce(excluded.requested_by, deployments.requested_by),
		approved_by = coalesce(excluded.approved_by, deployments.approved_by), approved_at = coalesce(excluded.approved_at, deployments.approved_at), rework_for=coalesce(excluded.rework_for,deployments.rework_for)
returning id::text as id, (xmax = 0)::boolean as inserted;

-- name: SetInstallationHealth :exec
update installations set health = sqlc.arg(health) where service_id = sqlc.arg(service_id) and environment_id = sqlc.arg(environment_id) and signal_at <= sqlc.arg(at);

-- name: SetInstallationURL :exec
update installations set url = sqlc.arg(url), updated_at = now() where service_id = sqlc.arg(service_id) and environment_id = sqlc.arg(environment_id) and url is null;

-- name: ChangeNumberAndEnvironment :one
select c.number, e.name from changes c, environments e where c.id = sqlc.arg(change_id) and e.id = sqlc.arg(environment_id);

-- name: ProductionVersionAt :one
select d.version from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
where d.service_id = sqlc.arg(service_id) and e.is_production and d.status in ('succeeded', 'running') and d.started_at <= sqlc.arg(at)
order by d.started_at desc limit 1;
