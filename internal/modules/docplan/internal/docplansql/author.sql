-- name: AuthoredDocs :many
-- Documenti richiesti di cui la persona è autrice (direttamente o con il suo gruppo): prima quelli da scrivere,
-- poi quelli in revisione, poi gli approvati. Un progetto chiuso o annullato non chiede più i documenti da scrivere.
select d.element_id as deliverable_id, pe.id as page_id, coalesce(pe.ref, '')::text as page_key, pe.title as page_title, de.title as name,
  coalesce(pj.ref, '')::text as project_key, pj.title as project_title, coalesce(ph.name, '')::text as phase, d.status,
  coalesce(po.name, '')::text as state, coalesce(po.category, '')::text as state_category, coalesce(k.controlled, false)::bool as controlled,
  coalesce(k.version, 0)::int as version, k.approved_version, pe.updated_at,
  coalesce((select array_agg(coalesce(m.display_name, g.name) order by coalesce(m.display_name, g.name))
    from role_assignments sh join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
    left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
    left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
    where sh.element_id = d.kb_page_id), '{}')::text[] as approvers
from ext_deliverable d
join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null
join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id and pe.deleted_at is null
join elements pj on pj.tenant_id = d.tenant_id and pj.id = d.project_id and pj.deleted_at is null
  and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
left join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
where d.internal and d.status <> 'cancelled'
  and (d.author_member_id = sqlc.arg(member_id)::uuid or d.author_group_id in (select member_groups(sqlc.arg(member_id)::uuid)))
  and not (d.status = 'pending' and pj.resolved_at is not null)
order by case d.status when 'pending' then 0 when 'delivered' then 1 else 2 end, pj.number, ph.ordinal nulls last, de.number;

-- name: AuthorDocByRef :one
-- Il documento della pagina indicata (chiave o id) se la persona ne è autrice, o se agisce da amministratore.
select d.element_id as deliverable_id, pe.id as page_id, coalesce(pe.ref, '')::text as page_key, pe.title as page_title, de.title as name,
  coalesce(pj.ref, '')::text as project_key, pj.title as project_title, coalesce(ph.name, '')::text as phase, d.status,
  coalesce(po.name, '')::text as state, coalesce(po.category, '')::text as state_category, coalesce(k.controlled, false)::bool as controlled,
  coalesce(k.version, 0)::int as version, k.approved_version, pe.updated_at,
  coalesce((select array_agg(coalesce(m.display_name, g.name) order by coalesce(m.display_name, g.name))
    from role_assignments sh join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
    left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
    left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
    where sh.element_id = d.kb_page_id), '{}')::text[] as approvers
from ext_deliverable d
join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null
join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id and pe.deleted_at is null
join elements pj on pj.tenant_id = d.tenant_id and pj.id = d.project_id and pj.deleted_at is null
  and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
left join kb_pages k on k.tenant_id = d.tenant_id and k.element_id = d.kb_page_id
left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
where d.internal and d.status <> 'cancelled'
  and (upper(pe.ref) = upper(sqlc.arg(ref)::text) or pe.id::text = sqlc.arg(ref)::text)
  and (sqlc.arg(as_admin)::bool
    or d.author_member_id = sqlc.arg(member_id)::uuid or d.author_group_id in (select member_groups(sqlc.arg(member_id)::uuid)))
limit 1;
