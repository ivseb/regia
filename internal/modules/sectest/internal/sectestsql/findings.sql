-- name: TestForFindings :one
select kind, stage, external_ref, application_ids::text[] as application_ids from ext_security_test where element_id = sqlc.arg(test_id) for update;

-- name: CountTestFindings :one
select count(*) from findings where security_test_element_id = sqlc.arg(test_id)::uuid;

-- name: TestProvider :one
select provider from ext_security_test where element_id = sqlc.arg(test_id);

-- name: FindingsOfTest :many
select f.id::text as id, coalesce(f.cve, '')::text as reference, coalesce(f.package, '')::text as title, f.severity, f.stage,
  (f.stage in ('open','taken','in_progress'))::bool as open, ae.ref::text as application,
  coalesce((select array_agg(r.ref order by r.ref) from elements r where r.id = any(f.requirement_ids)), '{}')::text[] as requirements
from findings f join elements ae on ae.tenant_id = f.tenant_id and ae.id = f.application_element_id
where f.security_test_element_id = sqlc.arg(test_id)::uuid order by f.cve, f.id;

-- name: TestCounts :one
-- I numeri del test che i fatti e il gate leggono.
select
  (select count(*) from security_test_checklist where test_element_id = sqlc.arg(test_id)::uuid and not done) as open_checklists,
  (select count(*) from security_test_checklist where test_element_id = sqlc.arg(test_id)::uuid and not done and due_on < sqlc.arg(today)::date) as late_checklists,
  count(*) filter (where f.stage in ('open','taken','in_progress')) as open_findings,
  count(*) filter (where f.stage in ('open','taken','in_progress') and f.severity = 'critical') as open_critical_findings,
  count(*) filter (where f.stage in ('open','taken','in_progress') and f.severity = 'high') as open_high_findings
from findings f where f.security_test_element_id = sqlc.arg(test_id)::uuid;

-- name: CountProjectPentests :one
select count(*) from ext_security_test where project_element_id = sqlc.arg(project_id)::uuid and stage <> 'cancelled' and kind = 'pentest';

-- name: TestFacts :one
select kind, stage, outcome from ext_security_test where element_id = sqlc.arg(test_id);
