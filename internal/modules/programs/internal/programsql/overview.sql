-- name: ProgramsConfiguration :one
select json_build_object(
 'programs',array(select json_build_object('id',w.id,'name',w.name,'revision',w.revision,'mode',w.visibility,'unit',coalesce(rd.holder_unit_id::text,''),'owner',w.manager_id,'triage',coalesce(w.triage_id::text,''),
 'descendants',coalesce(rd.holder_include_sub,false),'archived',w.archived,'until',coalesce(w.expires_on::text,''),
 'assignments',array(select json_build_object('member',coalesce(x.member_id::text,''),'team',coalesce(x.holder_unit_id::text,''),'group',coalesce(x.group_id::text,''),
 'duty',substr(r.key,6),'until',coalesce((x.expires_at-interval '1 day')::date::text,'')) from role_assignments x join roles r on r.id=x.role_id and r.key like 'unit\_%'
 where x.unit_id=w.id and x.origin='manual' order by x.created_at,x.id),
 'spaces',array(select a.space_id from program_spaces a join spaces s on s.id=a.space_id and not s.archived where a.program_id=w.id order by s.name),
 'applications',array(select json_build_object('id',application_id,'team',team_id,'planner',coalesce(planner_id::text,'')) from program_applications where program_id=w.id order by application_id))
 from org_units w left join lateral (select ra.holder_unit_id,ra.holder_include_sub from role_assignments ra
 join roles r on r.id=ra.role_id and r.key='unit_read' where ra.unit_id=w.id and ra.origin='system' limit 1) rd on true
 where w.kind='program' order by w.name),
 'members',array(select json_build_object('id',id,'name',display_name) from members where status='active' order by display_name),
 'groups',array(select json_build_object('id',id,'name',name) from groups order by name),
 'spaces',array(select json_build_object('id',s.id,'name',s.name,'kind',case when s.kind='knowledge' then 'knowledge' else 'delivery' end)
 from spaces s where not s.archived and (s.kind='knowledge' or exists(select from org_units t where t.kind='team' and t.space_id=s.id and not t.archived)) order by s.name),
 'teams',array(select json_build_object('id',id,'name',name,'space',space_id,'ready',exists(select from spaces sp where sp.id=space_id and not sp.archived and coalesce(sp.settings->>'access','')<>'restricted')) from org_units where kind='team' and not archived order by name),
 'units',array(select json_build_object('id',id,'name',name) from org_units where kind<>'program' order by name),
 'applications',array(select json_build_object('id',e.id,'name',e.title,'team',x.owner_team_id) from ext_application x
 join elements e on e.id=x.element_id where e.deleted_at is null and e.confidential_root_id is null order by e.title));

-- name: FocusUnits :one
-- Le unità che la persona può scegliere come perimetro, nell'ordine dell'albero. Chi lavora sull'azienda intera
-- (whole) le ha tutte; gli altri quelle di cui fanno parte, che guidano o su cui hanno un incarico, con quelle sotto
-- quando le guidano o l'incarico le comprende. L'unica società non si propone: sceglierla equivale a non scegliere. La
-- profondità conta solo le unità sopra che sono nell'elenco, così il rientro resta giusto anche in un elenco parziale.
with recursive held(id, sub) as materialized (
 select g.unit_id, g.include_sub from unit_grant_sources(sqlc.narg(viewer)::uuid) g where g.source <> 'membership'
 union all select m.unit_id, false from unit_members m where m.member_id = sqlc.narg(viewer)::uuid and (m.valid_to is null or m.valid_to >= current_date)),
 sole(id) as materialized (select min(c.id::text)::uuid from org_units c where c.kind = 'company' and not c.archived having count(*) = 1),
 tree(id, name, kind, shown, sub, depth, path) as (
 select u.id, u.name, u.kind, (g.every or g.own) and not g.sole, g.every or g.below, 0, array[u.name::text]
 from org_units u cross join lateral (select sqlc.arg(admin)::boolean or sqlc.arg(whole)::boolean and member_internal(sqlc.narg(viewer)::uuid) as every,
 exists(select from held h where h.id = u.id) as own, exists(select from held h where h.id = u.id and h.sub) as below,
 exists(select from sole s where s.id = u.id) as sole) g
 where u.parent_id is null and u.kind <> 'program' and not u.archived
 union all
 select u.id, u.name, u.kind, (t.sub or g.own) and not g.sole, t.sub or g.below, t.depth + t.shown::int, t.path || u.name::text
 from org_units u join tree t on u.parent_id = t.id cross join lateral (select exists(select from held h where h.id = u.id) as own,
 exists(select from held h where h.id = u.id and h.sub) as below, exists(select from sole s where s.id = u.id) as sole) g
 where u.kind <> 'program' and not u.archived)
select coalesce(json_agg(json_build_object('id', x.id, 'name', x.name, 'kind', x.kind, 'depth', x.depth) order by x.path), '[]')::json as units
 from tree x where x.shown;

-- name: ProgramsOverview :one
-- La conversione finale a json serve al generatore: sqlc 1.30 va in errore interno su json_build_object da solo.
with mine as materialized (select pd.program_id, pd.duty from program_duties(sqlc.narg(viewer)::uuid) pd), accessible as (
 select w.id, w.name, w.visibility from live_programs() w where sqlc.arg(admin)::boolean or w.id in (select m.program_id from mine m)
 ), standard as materialized (select (sqlc.arg(reads)::boolean and m.member_type = 'standard') as ok from members m where m.id = sqlc.narg(viewer)::uuid)
select json_build_object('admin', sqlc.arg(admin)::boolean, 'explore', exists(select from standard s where s.ok),
 'planning', exists(select from program_applications x join mine m on x.program_id = m.program_id
 where x.planner_id = sqlc.narg(viewer)::uuid and m.duty in ('test','business','coordinate')),
 'shared', exists(select from standard s where s.ok) and exists(
 select from program_publications p join live_programs() w on w.id = p.program_id
 where w.visibility = 'open' or w.visibility = 'summary' and p.published),
 'conditions', (select coalesce(json_agg(json_build_object('id', c.id, 'name', d.external_id, 'cycle', c.cycle_id, 'app', e.title, 'application', e.id,
 'due', c.due_on, 'target', c.target_version, 'canClose', (c.verifier_id = sqlc.narg(viewer)::uuid or sqlc.arg(admin)::boolean) and not d.open, 'workaround', c.workaround) order by c.due_on), '[]')
 from acceptance_conditions c join test_sets s on s.id = c.cycle_id and s.acceptance_status = 'signed'
 join test_defects d on d.id = c.defect_id join elements e on e.id = s.application_element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 where c.closed_at is null and (sqlc.arg(admin)::boolean or c.verifier_id = sqlc.narg(viewer)::uuid or c.owner_id = sqlc.narg(viewer)::uuid or s.acceptance_signed_by = sqlc.narg(viewer)::uuid or (c.due_on < current_date and exists(
 select from acceptance_targets t join mine a on a.program_id = t.program_id and a.duty = 'coordinate'
 join org_units w on w.id = t.program_id where t.cycle_id = c.cycle_id and w.manager_id = sqlc.narg(viewer)::uuid)))),
 'tasks', (select coalesce(json_agg(distinct jsonb_build_object('id', i.id, 'name', e.title, 'cycle', s.name, 'version', s.release)), '[]')
 from test_set_items i join test_sets s on i.test_set_id = s.id and s.origin = 'native' and s.status = 'open'
 join acceptance_targets t on t.cycle_id = s.id join mine m on m.program_id = t.program_id and m.duty in ('test','business','coordinate')
 join elements e on e.id = i.test_case_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 where i.assignee_id = sqlc.narg(viewer)::uuid and s.acceptance_status not in ('signed','requested') and i.status not in ('passed','na')),
 'programs', (select coalesce(json_agg(json_build_object('name', w.name, 'id', w.id, 'mode', w.visibility,
 'duties', (select coalesce(json_agg(m.duty), '[]') from mine m where m.program_id = w.id),
 'apps', (select coalesce(json_agg(json_build_object('id', e.id, 'name', e.title) order by e.title), '[]') from program_applications x join elements e on e.id = x.application_id
 where x.program_id = w.id and e.deleted_at is null and e.confidential_root_id is null
 and (sqlc.arg(admin)::boolean or exists(select from mine m where m.program_id = w.id and m.duty in ('business','test','coordinate'))))
 ) order by w.name), '[]') from accessible w),
 'units', sqlc.arg(units)::json)::json as overview;

-- name: ProgramsItems :one
with mine as materialized(select program_id from program_duties(sqlc.arg(viewer)::uuid) pd),
 visible as (select p.program_id,p.element_id,p.milestone,p.headline,p.summary,p.published,w.name,w.manager_id as owner_id,w.visibility as mode from program_publications p join live_programs() w on w.id=p.program_id
 where (sqlc.arg(program)::text='all' or exists(select from (select p.program_id as program union select x.program_id from program_participants x where x.element_id=p.element_id) ids
 where (sqlc.arg(program)::text='' or ids.program::text=sqlc.arg(program)::text) and (sqlc.arg(admin)::boolean or ids.program in(select program_id from mine)))))
 select coalesce(json_agg(result),'[]') from (
 select p.name as program, m.display_name as owner,p.milestone,e.ref,
 case when e.id is null then p.headline else e.title end as title,p.summary
 from visible p join members m on m.id=p.owner_id
 left join elements e on e.id=p.element_id and e.deleted_at is null
 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 and not exists(select from spaces s where s.id=e.space_id and s.settings->>'access'='restricted' and not sqlc.arg(admin)::boolean)
 where (e.id is not null or (p.published and p.mode='summary' and exists(select from members where id=sqlc.arg(viewer)::uuid and member_type='standard')))
 and (not sqlc.arg(mine)::boolean or e.assignee_id=sqlc.arg(viewer)::uuid or e.reporter_id=sqlc.arg(viewer)::uuid or exists(select from role_assignments sh
 where sh.element_id=e.id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(viewer)::uuid)))
 order by p.milestone nulls last,title limit 300) result;

-- name: PublishableElement :one
select e.id::text as id,(e.confidential_root_id is not null or coalesce(s.settings->>'access'='restricted',false))::boolean as private
 from elements e join element_types t on t.id=e.type_id join spaces s on s.id=e.space_id
 where e.ref=sqlc.arg(ref)::text and t.key in ('project','business_request') and e.deleted_at is null
 and (e.program_root_id is null or e.program_root_id=e.id) for update of e;

-- name: UpsertPublication :exec
insert into program_publications(tenant_id,element_id,program_id,headline,summary,milestone,published)
 values(app_tenant(),sqlc.arg(element)::uuid,sqlc.arg(program)::uuid,sqlc.arg(headline),sqlc.arg(summary),sqlc.narg(milestone)::text::date,sqlc.arg(published)::boolean)
 on conflict(tenant_id,element_id) do update set program_id=sqlc.arg(program)::uuid,headline=sqlc.arg(headline),summary=sqlc.arg(summary),milestone=sqlc.narg(milestone)::text::date,published=sqlc.arg(published)::boolean;

-- name: ClearProgramParticipants :exec
delete from program_participants where element_id=sqlc.arg(element)::uuid;

-- name: InsertProgramParticipant :exec
insert into program_participants values(app_tenant(),sqlc.arg(element)::uuid,sqlc.arg(program)::uuid);

-- name: ClaimProgramTree :exec
with recursive tree(id) as (select sqlc.arg(root)::uuid union
 select e.id from elements e join tree t on e.parent_id=t.id where e.program_root_id is null or e.program_root_id=sqlc.arg(root)::uuid)
 update elements set program_root_id=sqlc.arg(root)::uuid where id in(select id from tree) and program_root_id is null;
