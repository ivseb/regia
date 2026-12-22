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
