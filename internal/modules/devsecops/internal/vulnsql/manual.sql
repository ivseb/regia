-- name: FindApplicationByRef :one
select e.id::text from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and (lower(a.code) = lower(sqlc.arg(ref)::text) or e.id = (select element_ref_id(sqlc.arg(ref)::text)) or e.id::text = sqlc.arg(ref)::text)
order by (lower(a.code) = lower(sqlc.arg(ref)::text)) desc nulls last limit 1;

-- name: InsertManualFinding :one
insert into findings (tenant_id, fingerprint, source, cve, severity, application_element_id, status, stage,
  first_seen, last_seen, details, package, url, security_test_element_id, requirement_ids)
values (app_tenant(), sqlc.arg(fingerprint), sqlc.arg(source), sqlc.arg(cve)::text, sqlc.arg(severity), sqlc.arg(application_element_id)::uuid, 'open', 'open',
  sqlc.arg(first_seen), sqlc.arg(last_seen), sqlc.arg(details), sqlc.arg(package)::text, sqlc.narg(url), sqlc.narg(security_test_element_id)::uuid, sqlc.arg(requirement_ids)::uuid[])
returning id::text;

-- name: InsertManualCreatedEvent :exec
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, to_stage, note)
values (app_tenant(), sqlc.arg(finding_id), sqlc.arg(at), sqlc.narg(actor_id)::uuid, 'manual_created', 'open', sqlc.arg(note));

-- name: ManualFindingSource :one
select f.source, f.details, coalesce(m.display_name, '')::text as created_by, f.security_test_element_id
from findings f left join members m on m.tenant_id = f.tenant_id and m.id::text = f.details ->> 'created_by'
where f.id::text = sqlc.arg(id);

-- name: SecurityTestApplications :one
select coalesce(application_ids::text[], '{}')::text[] from ext_security_test where element_id = sqlc.arg(element_id);

-- name: ManualFindingForUpdate :one
select f.source, f.stage, f.severity, coalesce(f.package, '')::text as title, coalesce(f.cve, '')::text as ref, f.details,
  f.application_element_id, f.security_test_element_id
from findings f where f.id = sqlc.arg(id)
  and not exists (select 1 from elements hx where hx.id in (f.application_element_id, (select hs.application_element_id from services hs where hs.id = f.service_id))
  and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id)) for update;

-- name: SetManualFindingTitle :exec
update findings set package = sqlc.arg(title)::text where id = sqlc.arg(id);

-- name: SetManualFindingSeverity :exec
update findings set severity = sqlc.arg(severity) where id = sqlc.arg(id);

-- name: SetManualFindingDescription :exec
update findings set details = coalesce(details, '{}'::jsonb) || jsonb_build_object('description', sqlc.arg(description)::text) where id = sqlc.arg(id);

-- name: ApplicationInSecurityTest :one
select coalesce(sqlc.arg(application_id)::text = any(application_ids::text[]), false)::bool as in_test from ext_security_test where element_id = sqlc.arg(element_id);

-- name: MoveManualFinding :exec
update findings set application_element_id = sqlc.arg(application_element_id)::uuid, fingerprint = sqlc.arg(fingerprint) where id = sqlc.arg(id);

-- name: InsertManualEditedEvent :exec
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, note)
values (app_tenant(), sqlc.arg(finding_id), sqlc.arg(at), sqlc.narg(actor_id)::uuid, 'manual_edited', '');
