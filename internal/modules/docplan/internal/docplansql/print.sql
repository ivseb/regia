-- name: PageControl :one
select controlled, version, approved_version from kb_pages where element_id = sqlc.arg(page_id);

-- name: StatusOfPage :one
select status from ext_deliverable where internal and kb_page_id = sqlc.arg(page_id)::uuid limit 1;

-- name: ProjectOfPage :one
select pr.ref as project_key, pr.title as project_title, e.title as name from ext_deliverable d
join elements pr on pr.tenant_id = d.tenant_id and pr.id = d.project_id
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id
where d.internal and d.kb_page_id = sqlc.arg(page_id)::uuid limit 1;

-- name: CompletedVersionOfPage :one
select completed_version from ext_deliverable where internal and kb_page_id = sqlc.arg(page_id)::uuid limit 1;

-- name: PageVersionText :one
select coalesce(v.body->>'md', '')::text as text, v.approved_at, m.display_name as approved_by
from page_versions v left join members m on m.tenant_id = v.tenant_id and m.id = v.approved_by
where v.element_id = sqlc.arg(page_id) and v.version = sqlc.arg(version);

-- name: ApprovedByNames :many
select distinct coalesce(m.display_name, '')::text as name from approval_steps st
join approval_requests r on r.tenant_id = st.tenant_id and r.id = st.request_id
left join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
where r.element_id = sqlc.arg(page_id)::uuid and r.subject = 'kb_document' and r.status in ('approved', 'approved_with_conditions')
  and st.decision in ('approved', 'approved_with_conditions') and r.id = (select r2.id from approval_requests r2 where r2.element_id = sqlc.arg(page_id)::uuid
    and r2.subject = 'kb_document' and r2.status in ('approved', 'approved_with_conditions') order by r2.closed_at desc nulls last limit 1)
order by 1;

-- name: DecidedBy :one
select m.display_name, d.decided_at from ext_deliverable d left join members m on m.tenant_id = d.tenant_id and m.id = d.decided_by
where d.element_id = sqlc.arg(element_id);
