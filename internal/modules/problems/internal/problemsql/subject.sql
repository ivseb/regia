-- name: FindingSubject :one
select f.application_element_id, f.team_id, coalesce(f.cve, f.rule_ref, '') as cve, f.severity, coalesce(f.package, '') as package,
  coalesce(f.installed_version, '') as installed_version, coalesce(f.fixed_in, '') as fixed_in, f.due_at
from findings f where f.id::text = sqlc.arg(id)::text;

-- name: GateSubject :one
select application_element_id, request_element_id, environment, coalesce(version, '') as version, outcome, reasons
from gate_decisions where id::text = sqlc.arg(id)::text;

-- name: GateMessages :many
select coalesce(r->>'label', r->>'rule', '')::text as label, coalesce(r->>'message', '')::text as message
from gate_decisions d, jsonb_array_elements(d.reasons) r
where d.id::text = sqlc.arg(id)::text and r->>'status' in ('fail', 'warn');

-- name: RequirementImpact :one
select impact_id from ext_requirement where element_id = $1;

-- name: ImpactApplication :one
select application_id, team_id from ext_impact where element_id = $1;

-- name: ApplicationOwnerTeam :one
select owner_team_id from ext_application where element_id = $1;

-- name: AppRef :one
select e.id::text as id, coalesce(e.ref, '')::text as key, e.title from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where e.id::text = sqlc.arg(id)::text and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: TeamRef :one
select id::text as id, name, (space_id is not null)::boolean as has_space from org_units where kind = 'team' and id::text = sqlc.arg(id)::text and not archived;
