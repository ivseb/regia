-- name: UpsertEffectivenessRule :exec
insert into grc_effectiveness_rules (tenant_id, control_element_id, name, effective_when, at_risk_when, sources, active, updated_by)
values (app_tenant(), sqlc.arg(control_id), sqlc.arg(name), sqlc.arg(effective_when), sqlc.arg(at_risk_when), sqlc.arg(sources), sqlc.arg(active), sqlc.narg(updated_by))
on conflict (tenant_id, control_element_id) do update set name = excluded.name, effective_when = excluded.effective_when,
  at_risk_when = excluded.at_risk_when, sources = excluded.sources, active = excluded.active, updated_by = excluded.updated_by, updated_at = now();

-- name: DeleteEffectivenessRule :exec
delete from grc_effectiveness_rules where control_element_id = sqlc.arg(control_id);

-- name: LoadEffectivenessRule :one
select x.name, x.effective_when, x.at_risk_when, x.sources, x.active, coalesce(m.display_name, '')::text as updated_by, x.updated_at
from grc_effectiveness_rules x left join members m on m.tenant_id = x.tenant_id and m.id = x.updated_by
where x.control_element_id = sqlc.arg(control_id);

-- name: AllApplicationRefs :many
select e.id::text as id, e.ref from ext_application a
join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
order by e.number;

-- name: ApplicationRefsByIDs :many
select e.id::text as id, e.ref from ext_application a
join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where e.id = any(sqlc.arg(ids)::uuid[]) order by e.number;

-- name: OverdueFindingCounts :one
select (count(*) filter (where severity = 'critical'))::bigint as critical, count(*)::bigint as total from findings
where application_element_id = any(sqlc.arg(app_ids)::uuid[]) and stage in ('open','taken','in_progress') and due_at is not null and due_at < sqlc.arg(now)
and not exists (select 1 from services sa where sa.tenant_id = findings.tenant_id and sa.id = findings.service_id and sa.archived_at is not null);

-- name: CodeFindingCounts :one
select (count(*) filter (where validity = 'valid'))::bigint as valid_secrets,
  (count(*) filter (where category <> 'vulnerability' and due_at < sqlc.arg(now)))::bigint as overdue from findings
where application_element_id = any(sqlc.arg(app_ids)::uuid[]) and stage in ('open','taken','in_progress')
and not exists (select 1 from services sa where sa.tenant_id = findings.tenant_id and sa.id = findings.service_id and sa.archived_at is not null);

-- name: GateOutcomeCounts :one
select (count(*) filter (where outcome = 'pass'))::bigint as passed, (count(*) filter (where outcome = 'fail'))::bigint as failed
from gate_decisions where application_element_id = any(sqlc.arg(app_ids)::uuid[]) and created_at >= sqlc.arg(since);

-- name: ReleaseCounts :one
select (count(*) filter (where exists (select 1 from release_approvals ap
    left join environments ae on ae.tenant_id = ap.tenant_id and ae.id = ap.environment_id
    where ap.release_id = r.id and (ap.environment_id is null or ae.is_production))))::bigint as approved,
  (count(*) filter (where not exists (select 1 from sboms b where b.tenant_id = r.tenant_id and b.service_id = r.service_id and lower(b.version) = lower(r.version))))::bigint as without_sbom
from releases r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
where sv.application_element_id = any(sqlc.arg(app_ids)::uuid[]) and exists (select 1 from release_arrivals ra
  join environments en on en.tenant_id = ra.tenant_id and en.id = ra.environment_id and en.is_production
  where ra.release_id = r.id and ra.arrived_at >= sqlc.arg(since));

-- name: LastCollectorEvidence :one
select case when count(*) = 0 then null else max(valid_from) end from ext_evidence where collector = sqlc.arg(collector) and status = 'valid';

-- name: RecentEffectivenessDecisions :many
select d.id::text as id, d.proposed, d.decision, d.previous, d.resulting, d.note, coalesce(m.display_name, '')::text as decided_by, d.decided_at, d.reason
from grc_effectiveness_decisions d left join members m on m.tenant_id = d.tenant_id and m.id = d.decided_by
where d.control_element_id = sqlc.arg(control_id) order by d.decided_at desc limit 5;

-- name: IsControlOwner :one
select exists (select 1 from ext_control where element_id = sqlc.arg(element_id) and owner_id = sqlc.arg(owner_id));

-- name: ActiveRuleControlIDs :many
select control_element_id::text from grc_effectiveness_rules where active;

-- name: InsertEffectivenessDecision :exec
insert into grc_effectiveness_decisions (tenant_id, control_element_id, proposed, reason, decision, previous, resulting, note, decided_by)
values (app_tenant(), sqlc.arg(control_id), sqlc.arg(proposed), sqlc.arg(reason), sqlc.arg(decision), sqlc.arg(previous), sqlc.arg(resulting), sqlc.arg(note), sqlc.narg(decided_by));

-- name: SyncJobs :many
select control_element_id::text as control_id, sources from grc_effectiveness_rules
where active and cardinality(sources) > 0 and (sqlc.narg(control_id)::uuid is null or control_element_id = sqlc.narg(control_id)::uuid);

-- name: LatestApprovedRelease :one
select r.id::text as id, (sv.name || ' ' || r.version)::text as label, coalesce(r.release_url, '')::text as link, ap.approved_at
from releases r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
join release_approvals ap on ap.tenant_id = r.tenant_id and ap.release_id = r.id
left join environments ae on ae.tenant_id = ap.tenant_id and ae.id = ap.environment_id
where sv.application_element_id = sqlc.arg(app_id) and (ap.environment_id is null or ae.is_production) and exists (select 1 from release_arrivals ra
  join environments en on en.tenant_id = ra.tenant_id and en.id = ra.environment_id and en.is_production where ra.release_id = r.id) order by ap.approved_at desc limit 1;

-- name: LatestPassedGate :one
select id::text as id, (environment || ' ' || coalesce(version, ''))::text as label, created_at
from gate_decisions where application_element_id = sqlc.arg(app_id) and outcome = 'pass' order by created_at desc limit 1;

-- name: LatestSbom :one
select b.id::text as id, (sv.name || ' ' || b.version)::text as label, b.received_at
from sboms b join services sv on sv.tenant_id = b.tenant_id and sv.id = b.service_id
where sv.application_element_id = sqlc.arg(app_id) order by b.received_at desc limit 1;
