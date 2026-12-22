-- Servizi con vulnerabilità e senza produzione: l'elenco passa dal ruolo di piattaforma e copre tutti i tenant.
-- name: RealignCandidates :many
select s.tenant_id::text as tenant_id, s.id::text as service_id from services s
where s.archived_at is null and exists (select 1 from findings f where f.tenant_id = s.tenant_id and f.service_id = s.id)
  and not exists (select 1 from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production
    where d.tenant_id = s.tenant_id and d.service_id = s.id and d.status in ('succeeded', 'running'))
order by 1, 2;

-- name: VulnerabilityTenants :many
select tenant_id::text as tenant_id from findings where stage in ('open','taken','in_progress','exception')
union select tenant_id::text from vuln_exceptions where status in ('pending','approved')
union select tenant_id::text from vuln_statements where revoked_at is null;

-- Gli stadi aperti sono quelli di openStages (vulnpolicy.go): se cambiano, cambiano anche qui.
-- name: EscalationFindings :many
select id, application_element_id::text as application_id, coalesce(team_id::text, '')::text as team_id, coalesce(assignee_id::text, '')::text as assignee_id, severity, due_at
from findings
where stage in ('open','taken','in_progress') and due_at is not null and exception_id is null and application_element_id is not null
  and notice_level < sqlc.arg(level) and due_at + sqlc.arg(days)::int * interval '1 day' <= sqlc.arg(now)
order by due_at for update skip locked;

-- name: FindingsNoticeLevelSet :exec
update findings set notice_level = sqlc.arg(level) where id = any(sqlc.arg(ids)::uuid[]);

-- name: EscalationEventsAdd :exec
insert into vuln_events (tenant_id, finding_id, at, kind, note)
select app_tenant(), unnest(sqlc.arg(ids)::uuid[]), sqlc.arg(at)::timestamptz, 'escalation', sqlc.arg(note)::text;

-- name: EscalationTeamMembers :many
select member_id::text from unit_members where unit_id = sqlc.arg(unit_id) and (valid_to is null or valid_to >= current_date);

-- name: EscalationTeamLead :many
select manager_id::text from org_units where id = sqlc.arg(unit_id) and manager_id is not null;

-- name: EscalationUnitManager :many
select ou.manager_id::text from org_units t join org_units ou on ou.tenant_id = t.tenant_id and ou.id = t.parent_id
where t.id = sqlc.arg(unit_id) and ou.manager_id is not null;

-- name: EscalationParentManager :many
select pu.manager_id::text from org_units t
join org_units ou on ou.tenant_id = t.tenant_id and ou.id = t.parent_id
join org_units pu on pu.tenant_id = ou.tenant_id and pu.id = ou.parent_id
where t.id = sqlc.arg(unit_id) and pu.manager_id is not null;
