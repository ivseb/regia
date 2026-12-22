-- name: FixPolicyGet :one
select policy from fix_policy;

-- name: FixPolicySave :exec
insert into fix_policy (tenant_id, policy, updated_by, updated_at) values (app_tenant(), sqlc.arg(policy), sqlc.narg(updated_by), sqlc.arg(updated_at))
on conflict (tenant_id) do update set policy = excluded.policy, updated_by = excluded.updated_by, updated_at = excluded.updated_at;

-- name: FixAttemptsOpen :many
select id from fix_attempts where status in ('proposed','ready','merged','released');

-- name: FixAttemptLock :one
select id, number, status from fix_attempts where service_id = sqlc.arg(service_id) and ref = sqlc.arg(ref) for update;

-- name: FixAttemptNextNumber :one
select (coalesce(max(number), 0) + 1)::int from fix_attempts;

-- name: FixAttemptCreate :exec
insert into fix_attempts (tenant_id, id, number, service_id, application_element_id, ref, status, first_at, updated_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(number), sqlc.arg(service_id), sqlc.narg(application_element_id), sqlc.arg(ref), sqlc.arg(status), sqlc.arg(at), sqlc.arg(at));

-- name: FixAttemptUpdate :exec
update fix_attempts set application_element_id = coalesce(sqlc.narg(application_element_id)::uuid, application_element_id),
  base_version = coalesce(nullif(sqlc.arg(base_version)::text, ''), base_version), version = coalesce(nullif(sqlc.arg(version)::text, ''), version),
  status = sqlc.arg(status)::text, engine = sqlc.arg(engine), url = sqlc.narg(url), branch = sqlc.arg(branch),
  summary = sqlc.arg(summary), strategy = sqlc.arg(strategy), checks = sqlc.arg(checks), tests_before = sqlc.narg(tests_before), tests_after = sqlc.narg(tests_after),
  coverage_before = sqlc.narg(coverage_before), coverage_after = sqlc.narg(coverage_after),
  code_files = sqlc.narg(code_files), code_lines = sqlc.narg(code_lines), fixed = sqlc.arg(fixed), remaining = sqlc.arg(remaining),
  overrides = coalesce(sqlc.narg(overrides)::text[], overrides),
  updated_at = greatest(updated_at, sqlc.arg(at)), released_at = case when sqlc.arg(status)::text = 'released' then coalesce(released_at, sqlc.arg(at)) else released_at end
where id = sqlc.arg(id);

-- name: FixAttemptChangesClear :exec
delete from fix_attempt_changes where attempt_id = sqlc.arg(attempt_id);

-- name: FixAttemptChangeAdd :exec
insert into fix_attempt_changes (tenant_id, attempt_id, position, package, from_version, to_version, strategy, parent, layer)
values (app_tenant(), sqlc.arg(attempt_id), sqlc.arg(position), sqlc.arg(package), sqlc.arg(from_version), sqlc.arg(to_version), sqlc.arg(strategy), sqlc.arg(parent), sqlc.arg(layer));

-- name: FixAttemptFindingsLink :exec
insert into fix_attempt_findings (tenant_id, attempt_id, finding_id)
select app_tenant(), sqlc.arg(attempt_id), f.id from findings f where f.service_id = sqlc.arg(service_id) and (f.cve = any(sqlc.arg(fixed)::text[]) or f.aliases && sqlc.arg(fixed)::text[])
on conflict do nothing;

-- name: FixAttemptEventsAdd :exec
insert into vuln_events (tenant_id, finding_id, at, kind, from_stage, to_stage, note)
select app_tenant(), f.id, sqlc.arg(at), 'fix_attempt', f.stage, f.stage, sqlc.arg(note) from findings f
where f.id in (select finding_id from fix_attempt_findings where attempt_id = sqlc.arg(attempt_id));

-- name: FixOverrideOpen :exec
insert into fix_overrides (tenant_id, service_id, package, opened_by, opened_at)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(package), sqlc.arg(opened_by), sqlc.arg(opened_at)) on conflict do nothing;

-- name: FixOverridesClose :exec
update fix_overrides set closed_at = sqlc.arg(closed_at), closed_by = sqlc.arg(closed_by)::uuid
where service_id = sqlc.arg(service_id) and closed_at is null and not (lower(package) = any(sqlc.arg(kept)::text[])) and opened_by is distinct from sqlc.arg(closed_by)::uuid;

-- name: FixAttemptVerdict :one
select verdict from fix_attempts where id = sqlc.arg(id);

-- name: FixAttemptForEvaluation :one
select fa.service_id, fa.base_version, fa.version, fa.strategy, fa.status, a.criticality, fa.checks,
  fa.tests_before, fa.tests_after, fa.coverage_before, fa.coverage_after, fa.code_lines, fa.fixed
from fix_attempts fa left join ext_application a on a.tenant_id = fa.tenant_id and a.element_id = fa.application_element_id
where fa.id = sqlc.arg(id);

-- name: FixReportLatest :one
select id from vuln_reports where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)) order by scanned_at desc limit 1;

-- name: FixReportStillPresent :many
select distinct f.cve::text from vuln_report_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id
where l.report_id = sqlc.arg(report_id) and (f.cve = any(sqlc.arg(fixed)::text[]) or f.aliases && sqlc.arg(fixed)::text[]) order by 1;

-- name: FixReportIntroduced :many
with nr as (select f.cve, f.package from vuln_report_findings l join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id
            where l.report_id = sqlc.arg(report_id) and f.severity in ('critical','high')),
     br as (select id from vuln_reports where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(base_version)) order by scanned_at desc limit 1),
     bf as (select f.cve from br join vuln_report_findings l on l.tenant_id = app_tenant() and l.report_id = br.id
            join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id)
select distinct nr.cve::text from nr where exists (select 1 from br) and nr.cve not in (select cve from bf) order by 1;

-- name: FixAttemptDeclaredPackages :many
select lower(package)::text from fix_attempt_changes where attempt_id = sqlc.arg(attempt_id);

-- name: FixSbomLatest :one
select id from sboms where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)) order by received_at desc limit 1;

-- name: FixSbomComponents :many
select c.name, coalesce(c.version, '')::text as version from sbom_components sc join components c on c.tenant_id = sc.tenant_id and c.id = sc.component_id
where sc.sbom_id = sqlc.arg(sbom_id);

-- name: FixAttemptsToRecheck :many
select id from fix_attempts where service_id = sqlc.arg(service_id) and status not in ('failed','abandoned')
and (lower(version) = lower(sqlc.arg(version)) or lower(base_version) = lower(sqlc.arg(version)));

-- name: FixAttemptVerdictSave :exec
update fix_attempts set verdict = sqlc.arg(verdict)::text, reasons = sqlc.arg(reasons), recheck = sqlc.arg(recheck),
  approval_asked_at = case when sqlc.arg(active)::boolean and not rejected
      and array_position(array['green','yellow','red'], sqlc.arg(verdict)::text) > array_position(array['green','yellow','red'], approved_level)
      and (approval_asked_at is null or approval_decided_at is not null) then sqlc.arg(now) else approval_asked_at end,
  approval_decided_at = case when sqlc.arg(active)::boolean and not rejected
      and array_position(array['green','yellow','red'], sqlc.arg(verdict)::text) > array_position(array['green','yellow','red'], approved_level)
      then null else approval_decided_at end
where id = sqlc.arg(id);
