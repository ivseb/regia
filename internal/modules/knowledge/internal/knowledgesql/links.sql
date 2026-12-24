-- name: LinkDocument :execrows
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), sqlc.arg(id)::uuid, rt.id, sqlc.arg(source_id)::uuid, sqlc.arg(target_id)::uuid, sqlc.narg(created_by)::uuid
from relation_types rt where rt.key = sqlc.arg(relation_key)
on conflict do nothing;

-- name: UnlinkDocument :execrows
delete from relations r using relation_types rt, elements e, spaces sp
where rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation_key) and r.source_id = sqlc.arg(source_id)::uuid
  and e.tenant_id = r.tenant_id and e.id = r.target_id and sp.tenant_id = e.tenant_id and sp.id = e.space_id
  and (e.id::text = sqlc.arg(target)::text or e.id = (select element_ref_id(sqlc.arg(target)::text)));

-- name: DocumentsOf :many
with src as (
	select r.source_id as page_id, 'link' as via from relations r
	join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation_key)
	where r.target_id = sqlc.arg(element_id)::uuid
	union all
	select page_id, 'ref' from kb_refs where target_id = sqlc.arg(element_id)::uuid
	union all
	select page_id, 'snapshot' from kb_proof_points where target_id = sqlc.arg(element_id)::uuid and decision_id is not null
)
select distinct on (e.id) e.ref::text as key, e.title, s.key as space_key, s.name as space_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_category,
       coalesce(k.controlled, false)::bool as controlled, k.approved_version, coalesce((
         select jsonb_agg(jsonb_build_object('revision',p.revision,'at',p.recorded_at,'decision',p.decision_id is not null,
            'changed', p.target_stamp<>proof_target_stamp(p.tenant_id,p.target_id) or p.revision<>k.version) order by p.recorded_at desc)
           from kb_proof_points p where p.tenant_id=e.tenant_id and p.page_id=e.id and p.target_id=sqlc.arg(element_id)::uuid
       ),'[]'::jsonb) as points, src.via, e.updated_at
from src
join elements e on e.id = src.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
where e.space_id = any(sqlc.arg(space_ids)::uuid[])
order by e.id, src.via limit 200;
