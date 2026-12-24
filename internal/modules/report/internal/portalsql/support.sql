-- La richiesta aperta che la persona può appoggiare («È questa»), con l'indicazione se è già sua.
-- Il primo confronto sul membro è il criterio «mine» del portale: segnalatore o richiedente.
-- name: SupportTarget :one
select e.id::text as id, e.ref, (e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid))::bool as mine
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
  and e.id = (select element_ref_id(sqlc.arg(ref))) and ((e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid)) or sqlc.arg(can_read)::boolean);
