-- name: ResolveApplication :one
-- Trova un'applicazione del catalogo da codice, chiave o identificativo.
select e.id::text as id, e.ref::text as ref, coalesce(a.code, '')::text as code, e.title from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and (lower(a.code) = lower(sqlc.arg(ref)::text) or e.id = (select element_ref_id(sqlc.arg(ref)::text)) or e.id::text = sqlc.arg(ref)::text)
order by (lower(a.code) = lower(sqlc.arg(ref)::text)) desc nulls last limit 1;

-- name: ApplicationCode :one
select coalesce(nullif(a.code, ''), e.ref)::text from elements e left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id where e.id = sqlc.arg(id);

-- name: CreateTest :exec
insert into ext_security_test (tenant_id, element_id, kind, project_element_id, application_ids, versions, scope, cost_band, provider,
  external_ref, window_from, window_to, created_by)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(kind), sqlc.narg(project_id), sqlc.arg(application_ids)::uuid[], sqlc.arg(versions), sqlc.arg(scope), sqlc.arg(cost_band), sqlc.arg(provider),
  sqlc.narg(external_ref), sqlc.narg(window_from), sqlc.narg(window_to), sqlc.narg(created_by));

-- name: SetElementDue :exec
update elements set due_at = sqlc.narg(due_at) where id = sqlc.arg(id);

-- name: InheritProjectManagers :exec
-- Il PM del progetto segue il test.
insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id, holder_unit_id)
select app_tenant(), sqlc.arg(test_id)::uuid, sh.role_id, sh.member_id, sh.group_id, sh.holder_unit_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = sqlc.arg(project_id)::uuid and r.key = sqlc.arg(role)::text on conflict do nothing;

-- name: TestForUpdate :one
select kind, stage, scope, cost_band, provider, external_ref, versions, application_ids::text[] as application_ids, project_element_id,
  window_from, window_to, outcome, concluded_at, report_url from ext_security_test where element_id = sqlc.arg(test_id) for update;

-- name: SetElementTitle :exec
update elements set title = sqlc.arg(title), updated_at = now() where id = sqlc.arg(id);

-- name: UpdateTest :exec
update ext_security_test set kind = sqlc.arg(kind), scope = sqlc.arg(scope), cost_band = sqlc.arg(cost_band), provider = sqlc.arg(provider), external_ref = sqlc.narg(external_ref), versions = sqlc.arg(versions),
  application_ids = sqlc.arg(application_ids)::uuid[], project_element_id = sqlc.narg(project_id), window_from = sqlc.narg(window_from), window_to = sqlc.narg(window_to),
  outcome = sqlc.narg(outcome), concluded_at = sqlc.narg(concluded_at), report_url = sqlc.narg(report_url)
where element_id = sqlc.arg(test_id);

-- name: RemoveRoleAssignments :exec
delete from role_assignments where element_id = sqlc.arg(element_id)::uuid and role_id = (select id from roles where key = sqlc.arg(role)::text);

-- name: StageForUpdate :one
select stage from ext_security_test where element_id = sqlc.arg(test_id) for update;

-- name: ConcludeTest :exec
update ext_security_test set stage = sqlc.arg(stage), concluded_at = coalesce(concluded_at, now()) where element_id = sqlc.arg(test_id);

-- name: SetTestStage :exec
update ext_security_test set stage = sqlc.arg(stage)::text, concluded_at = case when sqlc.arg(stage)::text = 'concluded' then concluded_at else null end where element_id = sqlc.arg(test_id);

-- name: TestOutcome :one
select outcome from ext_security_test where element_id = sqlc.arg(test_id);

-- name: TestExtras :one
select versions, scope, cost_band, report_url, created_by from ext_security_test where element_id = sqlc.arg(test_id);

-- name: TestRoleHolders :many
select m.id::text as id, m.display_name as name from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id where sh.element_id = sqlc.arg(test_id)::uuid and r.key = sqlc.arg(role)::text order by m.display_name;

-- name: CountVerifiedRequirements :one
select count(*) from requirement_verifications where evidence_element_id = sqlc.arg(test_id)::uuid and collector = sqlc.arg(collector)::text and outcome = 'verified';

-- name: ApplicationRef :one
-- Un'applicazione riservata non risponde a chi non è fra chi la vede: né codice né nome.
select e.id::text as id, e.ref::text as ref, coalesce(a.code, '')::text as code, e.title from elements e
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.id = sqlc.arg(id) and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: TestBriefs :many
-- I test con i numeri dell'elenco; i filtri vuoti non limitano e «test_id» indica un solo test.
select e.id::text as id, e.ref::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category, x.kind, x.stage, x.external_ref, x.provider,
  x.application_ids::text[] as application_ids, x.project_element_id, x.window_from, x.window_to, x.outcome, x.concluded_at,
  (select count(*) from findings f where f.tenant_id = x.tenant_id and f.security_test_element_id = x.element_id and f.stage in ('open','taken','in_progress')) as open_findings,
  (select count(*) filter (where c.done) from security_test_checklist c where c.tenant_id = x.tenant_id and c.test_element_id = x.element_id) as checklist_done,
  (select count(*) from security_test_checklist c where c.tenant_id = x.tenant_id and c.test_element_id = x.element_id) as checklist_total,
  (select count(*) from security_test_checklist c where c.tenant_id = x.tenant_id and c.test_element_id = x.element_id and not c.done and c.due_on < sqlc.arg(today)::date) as checklist_late
from ext_security_test x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where (sqlc.narg(test_id)::uuid is null or x.element_id = sqlc.narg(test_id)::uuid)
  and (sqlc.narg(kind)::text is null or x.kind = sqlc.narg(kind)::text)
  and (sqlc.narg(stage)::text is null or x.stage = sqlc.narg(stage)::text)
  and (sqlc.narg(application_id)::uuid is null or sqlc.narg(application_id)::uuid = any(x.application_ids))
  and (sqlc.narg(project_id)::uuid is null or x.project_element_id = sqlc.narg(project_id)::uuid)
order by coalesce(x.window_from, x.concluded_at::date, e.created_at::date) desc, e.number desc;
