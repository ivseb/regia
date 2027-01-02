-- name: MyWork :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.key as type, t.name as type_name, coalesce(o.name, '') as state, coalesce(o.category, '') as category, s.key as space,
       po.name as priority, po.color as priority_color,
       -- da 1 (la prima priorità dell'elenco) a 0 (l'ultima): i nomi e il numero delle priorità li sceglie l'organizzazione
       case when po.id is not null then (select case when count(*) > 1 then 1 - (count(*) filter (where pa.ordinal < po.ordinal))::float8 / (count(*) - 1) end
          from options pa where pa.tenant_id = po.tenant_id and pa.option_set_id = po.option_set_id and (pa.id = po.id or not pa.archived))::float8 end as priority_urgency,
       case when jsonb_typeof(e.fields->(sqlc.arg(points_field)::text)) = 'number' then (e.fields->>(sqlc.arg(points_field)::text))::float8 end as points,
       case when e.due_at is null then null else to_char(e.due_at at time zone 'UTC', 'YYYY-MM-DD') end as due,
       (select sp.ref from relations r
          join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
          join elements sp on (sp.confidential_root_id is null or conf_viewer_ok(sp.confidential_root_id)) and sp.tenant_id = r.tenant_id and sp.id = r.target_id
          join spaces ss on ss.tenant_id = sp.tenant_id and ss.id = sp.space_id
         where r.source_id = e.id limit 1) as sprint,
       to_char(e.updated_at, 'YYYY-MM-DD"T"HH24:MI:SS"Z"') as updated_at
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join options po on po.tenant_id = e.tenant_id and po.id::text = e.fields->>(sqlc.arg(priority_field)::text)
where e.assignee_id = sqlc.arg(member_id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
  and (e.resolved_at is null or e.resolved_at > now() - interval '7 days')
  -- il documento chiesto da un progetto non è più lavoro di nessuno quando il progetto è chiuso o annullato (torna
  -- se si riapre), quando non è più richiesto e quando è già stato accettato
  and not exists (select 1 from ext_deliverable d
        join elements pj on pj.tenant_id = d.tenant_id and pj.id = d.project_id
       where d.tenant_id = e.tenant_id and d.kb_page_id = e.id
         and (pj.resolved_at is not null or d.status in ('accepted', 'cancelled')))
order by case o.category when 'in_progress' then 0 when 'todo' then 1 when 'done' then 2 else 3 end,
         o.ordinal nulls last, e.rank collate "C" nulls last, e.updated_at desc
limit 1000;

-- name: HasAssignee :one
select coalesce(assignee_id is not null, false)::bool from elements where id = $1;

-- name: PendingDefects :one
select exists(select from shared_defects where element_id = $1 and stage <> 'verified');
