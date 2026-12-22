-- name: FindChange :one
select c.id::text, c.number, c.aliases, c.title, re.ref as request_key, re.title as request_title, ro.name as request_state
from changes c
left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
where c.number = sqlc.arg(number)::text or sqlc.arg(number)::text = any(c.aliases)
   or c.element_id in (select e.id from elements e where e.ref = sqlc.arg(number)::text and e.deleted_at is null)
order by (c.number = sqlc.arg(number)::text) desc limit 1;

-- name: ServiceNowTableExists :one
select (to_regclass('servicenow_changes') is not null)::boolean;

-- name: ServiceNowChange :one
select coalesce(state::text, '')::text as state, coalesce(approval::text, '')::text as approval, coalesce(type::text, '')::text as type, planned_start, planned_end, actual_start, actual_end, coalesce(url::text, '')::text as url, sys_updated_on
from servicenow_changes where upper(number) = any(sqlc.arg(numbers)::text[]) order by sys_updated_on desc nulls last limit 1;

-- name: CertGateDecisions :many
select distinct on (coalesce(sv.name, ''), g.environment, coalesce(g.version, ''))
	coalesce(sv.name, '')::text as service, g.environment, coalesce(g.version, '')::text as version, g.outcome, g.overridden, g.created_at
from gate_decisions g left join services sv on sv.tenant_id = g.tenant_id and sv.id = g.service_id
left join elements ga on ga.tenant_id = sv.tenant_id and ga.id = sv.application_element_id
where (ga.confidential_root_id is null or conf_viewer_ok(ga.confidential_root_id))
  and (upper(g.change_number) = any(sqlc.arg(numbers)::text[])
   or exists (select 1 from releases r join release_arrivals ra on ra.release_id = r.id join environments en on en.tenant_id = ra.tenant_id and en.id = ra.environment_id
              where r.id in (select rc.release_id from release_changes rc where rc.change_id = sqlc.arg(change_id)::uuid) and r.service_id = g.service_id and lower(r.version) = lower(g.version) and lower(en.name) = lower(g.environment)))
order by coalesce(sv.name, ''), g.environment, coalesce(g.version, ''), g.created_at desc;

-- name: CertVersions :many
select c.version, c.generated_at, m.display_name, c.sha256, ee.ref
from release_certifications c
left join members m on m.tenant_id = c.tenant_id and m.id = c.generated_by
left join elements ee on ee.tenant_id = c.tenant_id and ee.id = c.evidence_id and ee.deleted_at is null and (ee.confidential_root_id is null or conf_viewer_ok(ee.confidential_root_id))
left join spaces es on es.tenant_id = ee.tenant_id and es.id = ee.space_id
where c.change_id = $1 order by c.version desc;

-- name: CertSnapshot :one
select snapshot from release_certifications where change_id = $1 and version = $2;

-- name: CertMapped :one
select exists (select 1 from gate_evidence_map where source = any(sqlc.arg(sources)::text[]));

-- name: NextCertVersion :one
select (coalesce(max(version), 0) + 1)::int from release_certifications where change_id = $1;

-- name: InsertCertification :one
insert into release_certifications (tenant_id, change_id, version, snapshot, sha256, generated_by, generated_at)
values (app_tenant(), $1, $2, $3, $4, $5, $6) returning id::text;

-- name: SetCertificationEvidence :exec
update release_certifications set evidence_id = (
	select e.id from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
	where e.id = element_ref_id(sqlc.arg(evidence_ref)::text)) where id = sqlc.arg(id)::uuid;
