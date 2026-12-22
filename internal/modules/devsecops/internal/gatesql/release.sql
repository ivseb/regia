-- name: ActiveEnvironments :many
select name, is_production from environments where not ignored order by ordinal, name;

-- name: RecordedReleaseDecision :one
with matching_changes as (
    select id, number, aliases from changes where number = sqlc.narg(change)::text or sqlc.narg(change)::text = any(aliases)
), component as (
    select id from application_release_services where lower(name) = lower(sqlc.arg(service)::text)
), deployment as (
    select max(d.started_at) as installed_at from application_deployments_live d
    join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
    where d.application_element_id::text = sqlc.arg(app_id)::text and lower(e.name) = lower(sqlc.arg(env)::text)
      and d.version = sqlc.arg(version)::text and d.status = 'succeeded'
      and (sqlc.arg(service)::text = '' or d.service_id in (select id from component))
      and (sqlc.narg(change)::text is null or d.change_id is null or d.change_id in (select id from matching_changes))
)
select g.outcome, g.overridden, coalesce(g.change_number,'')::text as change_number, coalesce(d.installed_at,g.created_at) as decided_at
from gate_decisions g cross join deployment d
where g.application_element_id::text = sqlc.arg(app_id)::text and lower(g.environment) = lower(sqlc.arg(env)::text) and g.version = sqlc.arg(version)::text
  and (sqlc.narg(change)::text is null or coalesce(g.change_number,'') = sqlc.narg(change)::text
    or exists (select 1 from matching_changes c where c.number = g.change_number or g.change_number = any(c.aliases)))
  and (sqlc.arg(service)::text = '' or g.service_id is null or g.service_id in (select id from component))
  and g.created_at <= coalesce(d.installed_at + interval '10 minutes', 'infinity'::timestamptz)
order by g.created_at desc limit 1;

-- name: LatestReportsByService :many
select distinct on(r.service_id,r.scanner) r.service_id, r.scanner, r.scanned_at, r.digest, r.id
from unnest(sqlc.arg(service_ids)::uuid[], sqlc.arg(versions)::text[]) v(sid,ver) join vuln_reports r on r.service_id=v.sid and lower(r.version)=lower(v.ver)
order by r.service_id,r.scanner,r.scanned_at desc,r.received_at desc,r.id desc;
