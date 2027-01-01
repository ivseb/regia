-- name: HeldProjects :many
-- I progetti aperti in cui il membro ha un ruolo, anche tramite un gruppo o un'unità, tranne quelli che guida: chi
-- guida il progetto lo porta avanti dalla sua pagina, e ogni fase gli chiederebbe un passaggio.
select e.id::text as id
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'project'
where e.deleted_at is null and e.resolved_at is null and not e.is_draft
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	and e.id in (select ra.element_id from role_assignments ra where ra.element_id is not null and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)))
	and not exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = 'project_manager'
		where ra.tenant_id = e.tenant_id and ra.element_id = e.id and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)))
order by e.updated_at limit 100;

-- name: OpenReturns :many
-- Le richieste che un progetto ha riportato al business e su cui il membro può decidere: chi l'ha aperta o chi ha uno dei ruoli dati.
select q.id::text as id, coalesce(q.ref, '')::text as key, q.title, coalesce(o.name, '')::text as state, d.outcome, d.reason, d.created_at,
	coalesce(m.display_name, '')::text as by, d.project_id::text as project_id,
	coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.ref end, '')::text as project_key,
	coalesce(case when (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) then p.title end, '')::text as project_title
from demand_returns d
join elements q on q.tenant_id = d.tenant_id and q.id = d.request_id and q.deleted_at is null and q.resolved_at is null
	and (q.confidential_root_id is null or conf_viewer_ok(q.confidential_root_id))
join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id and p.deleted_at is null
left join options o on o.tenant_id = q.tenant_id and o.id = q.state_id
left join members m on m.tenant_id = d.tenant_id and m.id = d.created_by
where d.status = 'open' and (q.reporter_id = sqlc.arg(member_id)::uuid or exists (
	select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = any(sqlc.arg(roles)::text[])
	where ra.tenant_id = q.tenant_id and ra.element_id = q.id and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id))))
order by d.created_at limit 100;
