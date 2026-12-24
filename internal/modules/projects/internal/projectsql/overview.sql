-- name: ProjectLeads :many
with leads as (
select sh.element_id,
    string_agg(coalesce(m.display_name,g.name),', ' order by sh.created_at) filter(where r.key='project_manager') manager,
    coalesce(string_agg(r.name || ' · ' || coalesce(m.display_name,g.name),', ' order by sh.created_at) filter(where r.key<>'project_manager'),'')::text coordinators
from role_assignments sh
join roles r on r.tenant_id=sh.tenant_id and r.id=sh.role_id
left join members m on m.tenant_id=sh.tenant_id and m.id=sh.member_id
left join groups g on g.tenant_id=sh.tenant_id and g.id=sh.group_id
where sh.element_id=any(@project_ids::uuid[]) and (r.key='project_manager' or r.key=any(@roles::text[]))
group by sh.element_id)
select element_id::text as project_id, coalesce(manager, '')::text manager, (manager is not null)::boolean has_manager, coordinators
from leads;

-- name: LatestReports :many
select distinct on (element_id) element_id::text as project_id, overall from status_reports
where element_id = any(@project_ids::uuid[]) and status = 'submitted' order by element_id, period_end desc;

-- name: ProjectsOfRequest :many
-- Prima i progetti non annullati, a partire da quello che porta budget e interventi della richiesta.
select p.id::text as id, coalesce(p.ref, '')::text as ref, p.title, (coalesce(o.category, '') = 'cancelled')::boolean as cancelled
from project_requests pr
join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
where pr.request_id = $1
order by (coalesce(o.category, '') = 'cancelled'), pr.carries_request_scope desc, pr.created_at, p.id;

-- name: HasOpenProjects :one
-- La richiesta resta aperta finché c'è un suo progetto in lavorazione.
select exists (select 1 from project_requests pr
join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
where pr.request_id = $1 and coalesce(o.category, '') not in ('done', 'cancelled'));

-- name: RequestIDs :many
select request_id::text from project_requests where project_id = $1 order by created_at;

-- name: SetDeadline :exec
update ext_project set deadline = $2 where element_id = $1;

-- name: RequestCandidates :many
select e.id::text from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = $1
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and coalesce(o.category, '') not in ('done', 'cancelled')
  -- Si può collegare anche la richiesta il cui progetto è stato annullato o a cui restano solo progetti aggiuntivi.
  and not exists (select 1 from project_requests pr
    join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
    left join options po on po.tenant_id = p.tenant_id and po.id = p.state_id
    where pr.request_id = e.id and pr.carries_request_scope and coalesce(po.category, '') <> 'cancelled')
  and (@filter_text::text = '' or e.title ilike '%' || @filter_text::text || '%' or (e.ref) ilike @filter_text::text || '%')
order by e.number desc limit 200;

-- name: PortalProject :one
select pr.project_id::text from project_requests pr
join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
  and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
where pr.request_id = $1
order by (coalesce(o.category, '') = 'cancelled'), pr.carries_request_scope desc, pr.created_at, pr.project_id limit 1;

-- name: PortalCoordinators :many
select r.name role_name, coalesce(m.display_name, g.name, '')::text holder from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = any(@roles::text[])
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = $1 and coalesce(m.display_name, g.name, '') <> ''
order by array_position(@roles::text[], r.key), 2;

-- name: ProjectIDs :many
select pr.project_id::text from project_requests pr
join elements e on e.tenant_id = pr.tenant_id and e.id = pr.project_id and e.deleted_at is null
where pr.request_id = $1 order by pr.created_at, pr.project_id;

-- name: ApplicationWork :many
select w.element_id::text, we.ref, we.title, w.project_id::text, pe.ref project_ref, pe.title project_title,
coalesce(wo.name, '') state, coalesce(wo.category, '') category, coalesce(po.category, '') project_category, ph.name phase, w.delivery_mode, t.name team, we.start_at, we.due_at
from ext_work_package w
join elements we on we.tenant_id = w.tenant_id and we.id = w.element_id and we.deleted_at is null and (we.confidential_root_id is null or conf_viewer_ok(we.confidential_root_id))
join spaces ws on ws.tenant_id = we.tenant_id and ws.id = we.space_id
left join options wo on wo.tenant_id = we.tenant_id and wo.id = we.state_id
join elements pe on pe.tenant_id = w.tenant_id and pe.id = w.project_id and pe.deleted_at is null and (pe.confidential_root_id is null or conf_viewer_ok(pe.confidential_root_id)) and not pe.is_draft
join spaces ps on ps.tenant_id = pe.tenant_id and ps.id = pe.space_id
left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
left join plan_phases ph on ph.tenant_id = w.tenant_id and ph.id = w.phase_id
left join org_units t on t.tenant_id = w.tenant_id and t.id = w.team_id
where w.application_id = $1 and coalesce(wo.category, '') <> 'cancelled' and coalesce(po.category, '') <> 'cancelled'
order by we.start_at nulls last, pe.number, we.number limit 500;

-- name: LockProject :exec
select id from elements where id=$1 for update;

-- name: ListIDs :many
select e.id::text from elements e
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
order by e.created_at desc,e.id limit @page_size::bigint offset @page_offset::bigint;

-- name: PortfolioIDs :many
select e.id::text from elements e
       join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'project'
       left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
       where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
and (@include_closed::boolean or coalesce(o.category, '') not in ('done', 'cancelled'))
order by e.start_at nulls last, e.number limit 200;

-- name: Waiting :many
with w as (
       select 'claim'::text kind, c.element_id, c.project_id, c.work_package_id, c.number, c.percent pct, c.amount_cents amt,
              c.submitted_by who, e.created_at since, c.note
       from ext_progress_claim c join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
       where c.status = 'submitted'
       union all
       select 'deliverable', d.element_id, d.project_id, d.work_package_id, 0, null, null, d.delivered_by, coalesce(d.delivered_at, e.updated_at), d.delivery_note
       from ext_deliverable d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id
       where d.status = 'delivered')
   select w.kind, e.id::text, e.ref, e.title, w.number, coalesce(w.pct, 0)::float8 pct, (w.pct is not null)::boolean has_pct, w.amt,
          p.id::text project_id, p.ref project_ref, p.title project_title, wp.id::text wp_id, wp.ref wp_ref, wp.title wp_title,
          m.display_name, w.since, w.note
   from w
   join elements e on e.tenant_id = app_tenant() and e.id = w.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
   join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
   join elements p on p.tenant_id = e.tenant_id and p.id = w.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
   join spaces pp on pp.tenant_id = p.tenant_id and pp.id = p.space_id
   join elements wp on wp.tenant_id = e.tenant_id and wp.id = w.work_package_id and wp.deleted_at is null and (wp.confidential_root_id is null or conf_viewer_ok(wp.confidential_root_id))
   join spaces wps on wps.tenant_id = wp.tenant_id and wps.id = wp.space_id
   left join members m on m.tenant_id = e.tenant_id and m.id = w.who
   where (w.project_id = sqlc.narg(project_id)::uuid or
(sqlc.narg(project_id)::uuid is null and p.resolved_at is null and (exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
       where sh.element_id = w.project_id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.narg(member_id)::uuid))
   or (not exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
       where sh.element_id = w.project_id)
       and exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'pmo'
       where sh.element_id = w.project_id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.narg(member_id)::uuid))))))
order by w.since limit @page_size::bigint;

-- name: PackageStates :many
select coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as category from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where w.project_id = $1;
