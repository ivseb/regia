-- name: CountOwnedControls :one
select count(*) from ext_control where element_id = any(sqlc.arg(control_ids)::uuid[]) and owner_id = sqlc.arg(owner_id);

-- name: LockEvidence :exec
select 1 from ext_evidence where element_id = sqlc.arg(element_id) for update;

-- name: InsertManualEvidence :exec
insert into ext_evidence (tenant_id, element_id, source, kind, url, page_element_id, scope_kind, target_element_id,
  target_org_unit_id, valid_from, valid_until, status, created_by)
values (app_tenant(), sqlc.arg(element_id), 'manual', sqlc.arg(kind), sqlc.narg(url), sqlc.narg(page_id), sqlc.arg(scope_kind),
  sqlc.narg(target_element_id), sqlc.narg(target_org_unit_id), sqlc.arg(valid_from), sqlc.narg(valid_until), 'draft', sqlc.narg(created_by));

-- name: LinkControls :exec
insert into grc_evidence_controls (tenant_id, evidence_element_id, control_element_id)
select app_tenant(), sqlc.arg(evidence_id), c from unnest(sqlc.arg(controls)::uuid[]) c on conflict do nothing;

-- name: LoadEvidenceSig :one
select e.id, e.ref, e.title, e.body_text, x.kind, coalesce(x.url, '')::text as url, coalesce(x.page_element_id::text, '')::text as page,
  x.scope_kind, coalesce(coalesce(x.target_element_id, x.target_org_unit_id)::text, '')::text as target, x.valid_from, x.valid_until, x.status,
  x.source, coalesce(x.collector, '')::text as collector, coalesce(x.created_by::text, '')::text as created_by,
  coalesce(x.validated_by::text, '')::text as validated_by, x.validated_at, coalesce(x.signature, '')::text as signature,
  coalesce((select array_agg(encode(a.sha256, 'hex')) from attachments a
    where a.tenant_id = x.tenant_id and a.element_id = x.element_id and a.removed_at is null), '{}')::text[] as attachments
from ext_evidence x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where x.element_id = sqlc.arg(element_id) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: EvidenceControlFrequencies :many
select x.frequency from grc_evidence_controls g join ext_control x on x.element_id = g.control_element_id
where g.evidence_element_id = sqlc.arg(evidence_id);

-- name: SignEvidence :exec
update ext_evidence set status = 'valid', valid_until = sqlc.arg(valid_until), validated_by = sqlc.arg(validated_by),
  validated_at = sqlc.arg(validated_at), signature = sqlc.arg(signature), status_note = sqlc.arg(status_note)
where element_id = sqlc.arg(element_id);

-- name: ChangeEvidenceStatus :execrows
update ext_evidence set status = sqlc.arg(status), status_note = sqlc.arg(status_note)
where element_id = sqlc.arg(element_id) and status = sqlc.arg(from_status);

-- name: AutoEvidenceByExternalRef :one
select e.ref from ext_evidence x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where x.collector = sqlc.arg(collector) and x.external_ref = sqlc.arg(external_ref);

-- name: ControlsSubscribedToCollector :many
select element_id::text from ext_control where sqlc.arg(collector)::text = any(collectors);

-- name: InsertAutoEvidence :exec
insert into ext_evidence (tenant_id, element_id, source, collector, external_ref, kind, url, scope_kind, target_element_id,
  target_org_unit_id, valid_from, valid_until, status, validated_by, validated_at, signature, created_by)
values (app_tenant(), sqlc.arg(element_id), 'automatic', sqlc.arg(collector), sqlc.arg(external_ref), sqlc.arg(kind), sqlc.narg(url),
  sqlc.arg(scope_kind), sqlc.narg(target_element_id), sqlc.narg(target_org_unit_id), sqlc.arg(valid_from), sqlc.arg(valid_until), 'valid',
  sqlc.narg(by), sqlc.arg(validated_at), sqlc.arg(signature), sqlc.narg(by));

-- name: ElementRefsByIDs :many
select e.ref from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.id = any(sqlc.arg(ids)::uuid[]) order by e.number;

-- name: EvidenceLinkedControls :many
select e.id, e.ref, e.title, case when true then x.owner_id = sqlc.narg(member_id) end as is_owner, coalesce(g.coverage, '')::text as coverage, g.via
from grc_evidence_controls g join elements e on e.tenant_id = g.tenant_id and e.id = g.control_element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join ext_control x on x.tenant_id = g.tenant_id and x.element_id = g.control_element_id
where g.evidence_element_id = sqlc.arg(evidence_id) order by e.number;

-- name: MemberDisplayNames :one
select coalesce((select display_name from members where id::text = sqlc.arg(validated_by)), '')::text as validated_by,
  coalesce((select display_name from members where id::text = sqlc.arg(created_by)), '')::text as created_by;

-- name: EvidenceExtra :one
select external_ref, status_note from ext_evidence where element_id = sqlc.arg(element_id);

-- name: ElementLinkByID :one
select e.id, e.ref, e.title from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where e.id = sqlc.arg(id);

-- name: EvidenceControlIDs :many
select control_element_id::text from grc_evidence_controls where evidence_element_id = sqlc.arg(evidence_id);

-- name: UpdateEvidenceFields :exec
update ext_evidence set url = sqlc.narg(url), page_element_id = nullif(sqlc.arg(page)::text, '')::uuid, scope_kind = sqlc.arg(scope_kind),
  target_element_id = sqlc.narg(target_element_id), target_org_unit_id = sqlc.narg(target_org_unit_id),
  valid_from = sqlc.arg(valid_from), valid_until = sqlc.narg(valid_until)
where element_id = sqlc.arg(element_id);

-- name: UnlinkOtherControls :exec
delete from grc_evidence_controls where evidence_element_id = sqlc.arg(evidence_id) and not (control_element_id::text = any(sqlc.arg(keep)::text[]));

-- name: EvidenceBackToDraft :exec
update ext_evidence set status = 'draft', signature = null, validated_by = null, validated_at = null, status_note = ''
where element_id = sqlc.arg(element_id);
