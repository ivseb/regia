-- name: EvidenceStatus :one
select status from ext_evidence where element_id = sqlc.arg(element_id);

-- name: EvidenceControlLinkExists :one
select exists (select 1 from grc_evidence_controls where evidence_element_id = sqlc.arg(evidence_id) and control_element_id = sqlc.arg(control_id));

-- name: UpsertEvidenceControlLink :exec
insert into grc_evidence_controls (tenant_id, evidence_element_id, control_element_id, coverage, note, via, linked_by)
values (app_tenant(), sqlc.arg(evidence_id), sqlc.arg(control_id), sqlc.narg(coverage), sqlc.narg(note), sqlc.arg(via), sqlc.narg(linked_by))
on conflict (tenant_id, evidence_element_id, control_element_id) do update
set coverage = excluded.coverage, note = excluded.note, via = excluded.via, linked_by = excluded.linked_by;

-- name: EvidenceControlRefs :one
select (select e.ref from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where e.id = sqlc.arg(evidence_id)) as evidence_ref,
  (select e.ref from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where e.id = sqlc.arg(control_id)) as control_ref;
