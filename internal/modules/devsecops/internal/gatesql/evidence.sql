-- name: MappedControls :many
select m.source, e.ref::text as ref, m.valid_days
from gate_evidence_map m join elements e on e.tenant_id = m.tenant_id and e.id = m.control_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where m.source = any(sqlc.arg(sources)::text[]) and (sqlc.arg(production)::bool or not m.production_only) order by m.source, e.number;

-- name: ApplicationRef :one
select e.ref::text from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.id = $1;

-- name: EvidenceMapItems :many
select m.source, e.ref::text as ref, e.title, m.valid_days, m.production_only
from gate_evidence_map m join elements e on e.tenant_id = m.tenant_id and e.id = m.control_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id order by m.source, e.number;

-- name: ControlOptions :many
select e.ref::text as ref, e.title from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'control'
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.number,e.id;

-- name: PipelineCheckNames :many
select distinct lower(c->>'name') from (
		select checks from releases order by released_at desc limit 300) r, jsonb_array_elements(r.checks) c
union select distinct lower(c->>'name') from (select checks from check_runs order by at desc limit 300) k, jsonb_array_elements(k.checks) c
order by 1 limit 100;

-- name: ControlByRef :one
select e.id from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'control'
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = (select element_ref_id(sqlc.arg(ref)::text));

-- name: DeleteEvidenceMap :exec
delete from gate_evidence_map;

-- name: InsertEvidenceMap :exec
insert into gate_evidence_map (tenant_id, source, control_element_id, valid_days, production_only, created_by)
values (app_tenant(), $1, $2, $3, $4, $5);
