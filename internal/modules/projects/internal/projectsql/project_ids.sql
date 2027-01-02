-- name: ListIDs :many
-- Senza page_size arrivano tutti: lo chiede chi filtra poi su numeri calcolati nel codice, come il semaforo.
select e.id::text as id, count(*) over()::bigint as total from elements e
       join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'project'
       left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
       where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
       and not(e.space_id=any(@hidden::uuid[])) and (@scope::uuid[] is null or e.id=any(@scope))
       and (@filter_text::text='' or strpos(lower(concat_ws(' ', e.ref,e.title,o.name)),lower(@filter_text))>0 or exists(
         select 1 from role_assignments sh
         join roles r on r.tenant_id=sh.tenant_id and r.id=sh.role_id
         left join members m on m.tenant_id=sh.tenant_id and m.id=sh.member_id
         left join groups g on g.tenant_id=sh.tenant_id and g.id=sh.group_id
         where sh.element_id=e.id and (r.key='project_manager' or r.key=any(@roles::text[]))
         and strpos(lower(concat_ws(' ',r.name,m.display_name,g.name)),lower(@filter_text))>0))
and (@include_closed::boolean or coalesce(o.category, '') not in ('done', 'cancelled'))
order by e.created_at desc,e.id limit sqlc.narg(page_size)::bigint offset @page_offset::bigint;

-- name: PortfolioIDs :many
select e.id::text from elements e
       join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'project'
       left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
       where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
and (@include_closed::boolean or coalesce(o.category, '') not in ('done', 'cancelled'))
order by e.start_at nulls last, e.number;
