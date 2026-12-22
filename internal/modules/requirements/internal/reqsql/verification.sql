-- name: RequirementAttachments :many
select id::text as id, name, encode(sha256, 'hex')::text as sha256 from attachments
where element_id = sqlc.arg(element_id)::uuid and id::text = any(sqlc.arg(ids)::text[]) and removed_at is null order by id;

-- name: AttachmentsByIDs :many
select id::text as id, name, encode(sha256, 'hex')::text as sha256 from attachments where id = any(sqlc.arg(ids)::uuid[]) order by name;

-- name: Verifications :many
select v.id::text as id, ie.ref::text as impact_key, v.outcome, v.method, v.collector, v.note, v.links, v.attachment_ids::text[] as att_ids,
	(select ee.ref from elements ee join spaces ss on ss.tenant_id = ee.tenant_id and ss.id = ee.space_id where (ee.confidential_root_id is null or conf_viewer_ok(ee.confidential_root_id)) and ee.id = v.evidence_element_id) as evidence_key,
	case when v.evidence_element_id is null then null else (select ee.title from elements ee where (ee.confidential_root_id is null or conf_viewer_ok(ee.confidential_root_id)) and ee.id = v.evidence_element_id) end as evidence_title,
	m.display_name as by, v.verified_at as at, v.signature
from requirement_verifications v
join elements ie on (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.tenant_id = v.tenant_id and ie.id = v.impact_id
join spaces s on s.tenant_id = ie.tenant_id and s.id = ie.space_id
left join members m on m.tenant_id = v.tenant_id and m.id = v.verified_by
where v.requirement_id = $1 order by v.verified_at desc, v.id;

-- name: InsertVerification :exec
insert into requirement_verifications (tenant_id, id, requirement_id, impact_id, outcome, method, note, links,
	attachment_ids, evidence_element_id, verified_by, verified_at, signature)
values (app_tenant(), $1, $2, $3, $4, 'manual', $5, $6, sqlc.arg(attachment_ids)::uuid[], sqlc.narg(evidence_element_id), sqlc.narg(verified_by), $8, $9);

-- name: InsertAutomaticVerification :exec
insert into requirement_verifications (tenant_id, id, requirement_id, impact_id, outcome, method, collector,
	note, links, verified_at, signature)
values (app_tenant(), $1, $2, $3, 'verified', 'automatic', sqlc.arg(collector)::text, $4, $5, $6, $7);

-- name: InsertSectestVerification :exec
insert into requirement_verifications (tenant_id, id, requirement_id, impact_id, outcome, method, collector,
	note, links, evidence_element_id, verified_by, verified_at, signature)
values (app_tenant(), $1, $2, $3, $4, 'automatic', sqlc.arg(collector)::text, $5, '{}', sqlc.arg(evidence_element_id)::uuid, sqlc.narg(verified_by), $6, $7);
