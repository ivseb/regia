-- name: UpsertProgramUnit :one
insert into org_units(tenant_id,id,name,kind,manager_id,parent_id,visibility,expires_on,archived,triage_id)
 select app_tenant(),coalesce(sqlc.narg(id)::uuid,gen_random_uuid()),sqlc.arg(name),'program',m.id,sqlc.narg(parent)::uuid,sqlc.arg(mode),sqlc.narg(until)::text::date,sqlc.arg(archived)::boolean,sqlc.narg(triage)::uuid from members m
 where m.id=sqlc.arg(owner)::uuid and m.status='active' and ((sqlc.narg(id)::uuid is null and sqlc.arg(revision)::int=0) or exists(select from org_units where id=sqlc.narg(id)::uuid and kind='program' and revision=sqlc.arg(revision)::int))
 on conflict(tenant_id,id) do update set name=sqlc.arg(name),visibility=sqlc.arg(mode),manager_id=sqlc.arg(owner)::uuid,parent_id=sqlc.narg(parent)::uuid,
 expires_on=sqlc.narg(until)::text::date,archived=sqlc.arg(archived)::boolean,triage_id=sqlc.narg(triage)::uuid,revision=org_units.revision+1
 where org_units.kind='program' and org_units.revision=sqlc.arg(revision)::int
 returning id::text;

-- name: ClearProgramApplications :exec
delete from program_applications where program_id=sqlc.arg(program)::uuid;

-- name: InsertProgramApplication :execrows
insert into program_applications(tenant_id,program_id,application_id,team_id,planner_id)
 select app_tenant(),sqlc.arg(program)::uuid,x.element_id,t.id,sqlc.narg(planner)::uuid from ext_application x join elements e on e.id=x.element_id
 join org_units t on t.id=coalesce(sqlc.narg(team)::uuid,sqlc.narg(triage)::uuid) and t.kind='team' and not t.archived
 join spaces sp on sp.id=t.space_id and not sp.archived and coalesce(sp.settings->>'access','')<>'restricted'
 where x.element_id=sqlc.arg(application)::uuid and e.deleted_at is null and e.confidential_root_id is null
 and (sqlc.narg(planner)::uuid is null or exists(select from members m where m.id=sqlc.narg(planner)::uuid and m.status='active' and m.member_type<>'supplier'));

-- name: ClearProgramAssignments :exec
delete from role_assignments where unit_id=sqlc.arg(program)::uuid
 and role_id in (select id from roles where key like 'unit\_%');

-- name: InsertProgramRead :exec
insert into role_assignments(tenant_id,role_id,unit_id,holder_unit_id,holder_include_sub,origin)
 select app_tenant(),r.id,sqlc.arg(program)::uuid,sqlc.arg(unit)::uuid,sqlc.arg(descendants)::boolean,'system' from roles r where r.key='unit_read';

-- name: InsertProgramAssignment :execrows
insert into role_assignments(tenant_id,role_id,unit_id,member_id,group_id,holder_unit_id,expires_at,origin)
 select app_tenant(),r.id,sqlc.arg(program)::uuid,sqlc.narg(member_id)::uuid,sqlc.narg(group_id)::uuid,sqlc.narg(team)::uuid,(sqlc.narg(until)::text::date+1)::timestamptz,'manual' from roles r where r.key='unit_'||sqlc.arg(duty)::text;

-- name: ClearProgramSpaces :exec
delete from program_spaces where program_id=sqlc.arg(program)::uuid;

-- name: InsertProgramSpaces :execrows
insert into program_spaces(tenant_id,program_id,space_id)
 select app_tenant(),sqlc.arg(program)::uuid,s.id from spaces s where s.id=any(sqlc.arg(spaces)::uuid[]) and not s.archived
 and (s.kind='knowledge' or exists(select from org_units t where t.kind='team' and t.space_id=s.id and not t.archived));

-- name: ProgramAudience :one
select coalesce(json_agg(x),'[]') from (
 select m.id,m.display_name as name,array_agg(d.duty order by d.duty) duties,
 array(select e.title from program_applications x join elements e on e.id=x.application_id
 where x.program_id::text=sqlc.arg(id)::text and x.planner_id=m.id and e.deleted_at is null and e.confidential_root_id is null
 and exists(select from program_duties(m.id) a where a.program_id=x.program_id and a.duty in ('business','test','coordinate'))
 order by e.title) planning from members m
 cross join lateral program_duties(m.id) d where d.program_id::text=sqlc.arg(id)::text group by m.id,m.display_name order by m.display_name,m.id) x;
