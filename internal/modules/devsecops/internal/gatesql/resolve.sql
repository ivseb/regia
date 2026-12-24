-- name: ElementRefByID :one
select e.id, e.ref::text as ref, a.code, e.title, t.key
from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id where e.id = $1;

-- name: ServiceByName :one
select id, application_element_id from application_release_services where lower(name) = lower(sqlc.arg(name)::text);

-- name: PipelineServices :many
select id, name from application_release_services where archived_at is null and application_element_id = sqlc.arg(application_id)::uuid and first_seen_at is not null order by name;

-- name: RequestByRef :one
select e.id from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and (e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text))) limit 1;

-- name: RequestOfChange :one
select request_element_id from changes where number = sqlc.arg(number)::text or sqlc.arg(number)::text = any(aliases) limit 1;

-- name: ChangeNumbers :many
select c.number, c.aliases from changes c
where (sqlc.arg(number)::text <> '' and (c.number = sqlc.arg(number)::text or sqlc.arg(number)::text = any(c.aliases)))
   or (sqlc.arg(request_id)::text <> '' and c.request_element_id::text = sqlc.arg(request_id)::text);

-- name: ServiceNowChange :one
select x.number, x.state, x.approval, x.url from servicenow_changes x
join integrations i on i.tenant_id = x.tenant_id and i.id = x.integration_id and i.active
where upper(x.number) = any(sqlc.arg(numbers)::text[]) order by x.sys_updated_on desc limit 1;

-- name: LatestReportVersions :many
select distinct on (service_id) service_id, version from vuln_reports
where service_id = any(sqlc.arg(service_ids)::uuid[]) order by service_id, scanned_at desc;

-- name: MemberNameOrEmpty :one
select coalesce(display_name, '') from members where id = $1;

-- name: ChangeScopeAllowed :one
select
    ((snapshot->'apps') ? sqlc.arg(app_id)::text
    and not exists (select from change_artifacts a where a.change_id=sqlc.arg(change_id) and a.revision=sqlc.arg(revision) and a.svc::text=sqlc.arg(service_id)::text and a.version=sqlc.arg(version)::text and a.digest<>sqlc.arg(digest)::text and (sqlc.arg(digest)::text<>'' or not sqlc.arg(probe)::bool))
    and not exists (select from jsonb_array_elements(snapshot->'targets') t where t->>'app'=sqlc.arg(app_id)::text and t->>'svc'=sqlc.arg(service_id)::text and t->>'version'=sqlc.arg(version)::text and coalesce(t->>'digest','')<>'' and t->>'digest'<>sqlc.arg(digest)::text and (sqlc.arg(digest)::text<>'' or not sqlc.arg(probe)::bool))
    and not exists(select from change_scope_bindings b where b.change_id=sqlc.arg(change_id) and b.revision=sqlc.arg(revision) and b.app::text=sqlc.arg(app_id)::text
     and (sqlc.arg(service_id)::text='' or b.svc::text=sqlc.arg(service_id)::text) and (b.version<>sqlc.arg(version)::text or sqlc.arg(service_id)::text=''))
    and (not exists(select from jsonb_array_elements(snapshot->'targets') t where t->>'app'=sqlc.arg(app_id)::text)
     or exists(select from jsonb_array_elements(snapshot->'targets') t where t->>'app'=sqlc.arg(app_id)::text
      and (t->>'svc' is null or t->>'svc'=sqlc.arg(service_id)::text) and t->>'version'=sqlc.arg(version)::text
      and (t->>'origin'<>'plan' or t->>'env'='' or lower(t->>'env')=sqlc.arg(env)::text))))::bool
    from change_scope_revisions where change_id=sqlc.arg(change_id) and revision=sqlc.arg(revision) and superseded_at is null and granted_at is not null;

-- name: LatestCheckRun :one
select checks, commit, id, at from check_runs where service_id = $1 order by (pull_request is null) desc, at desc limit 1;

-- name: CheckRunByCommit :one
select checks, commit, id, at from check_runs where service_id = $1 and commit = $2 order by at desc limit 1;

-- name: RecentDecision :one
select id from gate_decisions where application_element_id = $1 and digest = $2 and created_at > now() - interval '5 minutes'
order by created_at desc limit 1;

-- name: InsertDecision :exec
insert into gate_decisions (tenant_id, id, application_element_id, request_element_id, service_id, environment, version, commit,
	change_number, outcome, raw_outcome, mode, overridden, override_id, reasons, digest, actor_member_id, artifact_digest, override_scope)
values (app_tenant(), sqlc.arg(id), sqlc.arg(application_id), sqlc.narg(request_id), sqlc.narg(service_id), sqlc.arg(environment), sqlc.narg(version), sqlc.narg(commit),
	sqlc.narg(change_number), sqlc.arg(outcome), sqlc.arg(raw_outcome), sqlc.arg(mode), sqlc.arg(overridden), sqlc.narg(override_id), sqlc.arg(reasons), sqlc.arg(digest), sqlc.narg(actor_member_id), sqlc.narg(artifact_digest), sqlc.narg(override_scope));
