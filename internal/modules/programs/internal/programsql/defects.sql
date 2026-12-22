-- name: DefectTeam :one
select t.id,s.key from program_applications x join org_units t on t.id=x.team_id and not t.archived
 join spaces s on s.id=t.space_id and not s.archived and coalesce(s.settings->>'access','')<>'restricted'
 join elements e on e.id=x.application_id and e.deleted_at is null and e.confidential_root_id is null
 join org_units w on w.id=x.program_id and w.kind='program' and not w.archived
 where x.program_id=sqlc.arg(program)::uuid and x.application_id=sqlc.arg(application)::uuid and (sqlc.arg(admin)::boolean or exists(select from program_duties(sqlc.arg(member)::uuid) d
 where d.program_id=x.program_id and d.duty in ('coordinate','business','test')));

-- name: ExistingDefect :one
select element_id from shared_defects where reporter_id=sqlc.arg(reporter)::uuid and request_id=sqlc.arg(request)::uuid and program_id=sqlc.arg(program)::uuid and application_id=sqlc.arg(application)::uuid and not hidden;

-- name: InsertSharedDefect :exec
insert into shared_defects(tenant_id,element_id,program_id,application_id,team_id,reporter_id,request_id,ref,headline,observed,expected,impact,urgency,severity,origin)
 values(app_tenant(),sqlc.arg(element)::uuid,sqlc.arg(program)::uuid,sqlc.arg(application)::uuid,sqlc.arg(team)::uuid,sqlc.arg(reporter)::uuid,sqlc.arg(request)::uuid,sqlc.arg(ref),sqlc.arg(headline),sqlc.arg(observed),sqlc.arg(expected),sqlc.arg(impact),sqlc.arg(urgency),sqlc.arg(severity),sqlc.arg(origin));

-- name: InsertDefectCheck :exec
insert into defect_checks(tenant_id,element_id,member_id) values(app_tenant(),sqlc.arg(element)::uuid,sqlc.arg(member)::uuid);

-- name: DefectList :one
with scope as (
 select d.*,t.name team,e.title application,program_team_access(d.team_id,sqlc.arg(member)::uuid) or sqlc.arg(admin)::boolean as technical,
 exists(select from defect_checks c where c.element_id=d.element_id and c.member_id=sqlc.arg(member)::uuid and c.verified_at is null) as assigned,
 exists(select from program_duties(sqlc.arg(member)::uuid) g join program_applications x on x.program_id=g.program_id
 where g.program_id=d.program_id and x.application_id=d.application_id and g.duty in ('coordinate','business','test')) as participant
 from shared_defects d join org_units t on t.id=d.team_id join elements e on e.id=d.application_id
 where not d.hidden and e.deleted_at is null and e.confidential_root_id is null
), allowed as (select *,assigned and (participant) as verifier from scope
 where technical or participant) select coalesce(json_agg(result),'[]') from (
 select d.element_id id,d.ref,d.program_id program,d.team,d.application,d.headline,d.observed,d.expected,d.impact,d.urgency,d.severity,d.stage,d.origin,
 d.version,d.environment,d.revision,d.technical,d.verifier or sqlc.arg(admin)::boolean as verifier,
 array(select json_build_object('id',u.id,'name',m.display_name,'action',u.action,'message',u.message,
 'internal',u.internal,'file',u.file_name,'at',u.created_at) from defect_updates u join members m on m.id=u.author_id
 where u.element_id=d.element_id and (not u.internal or d.technical) order by u.created_at,u.id) as updates
 from allowed d order by d.updated_at desc limit 300) result;

-- name: DefectParticipant :one
with scope as (
 select d.*,t.name team,e.title application,program_team_access(d.team_id,sqlc.arg(member)::uuid) or sqlc.arg(admin)::boolean as technical,
 exists(select from defect_checks c where c.element_id=d.element_id and c.member_id=sqlc.arg(member)::uuid and c.verified_at is null) as assigned,
 exists(select from program_duties(sqlc.arg(member)::uuid) g join program_applications x on x.program_id=g.program_id
 where g.program_id=d.program_id and x.application_id=d.application_id and g.duty in ('coordinate','business','test')) as participant
 from shared_defects d join org_units t on t.id=d.team_id join elements e on e.id=d.application_id
 where not d.hidden and e.deleted_at is null and e.confidential_root_id is null
), allowed as (select *,assigned and (participant) as verifier from scope
 where technical or participant) select stage,technical::boolean as technical,verifier::boolean as verifier,revision from allowed where element_id::text=sqlc.arg(id)::text;

-- name: DefectEvidence :one
with scope as (
 select d.*,t.name team,e.title application,program_team_access(d.team_id,sqlc.arg(member)::uuid) or sqlc.arg(admin)::boolean as technical,
 exists(select from defect_checks c where c.element_id=d.element_id and c.member_id=sqlc.arg(member)::uuid and c.verified_at is null) as assigned,
 exists(select from program_duties(sqlc.arg(member)::uuid) g join program_applications x on x.program_id=g.program_id
 where g.program_id=d.program_id and x.application_id=d.application_id and g.duty in ('coordinate','business','test')) as participant
 from shared_defects d join org_units t on t.id=d.team_id join elements e on e.id=d.application_id
 where not d.hidden and e.deleted_at is null and e.confidential_root_id is null
), allowed as (select *,assigned and (participant) as verifier from scope
 where technical or participant) select u.file_name,u.file_hash from defect_updates u join allowed d on d.element_id=u.element_id
 where u.id::text=sqlc.arg(id)::text and not u.internal and u.file_hash<>'';

-- name: InsertDefectUpdate :exec
insert into defect_updates(tenant_id,element_id,author_id,action,message,internal,file_name,file_hash)
 values(app_tenant(),sqlc.arg(element)::uuid,sqlc.arg(author)::uuid,sqlc.arg(action),sqlc.arg(message),sqlc.arg(internal)::boolean,sqlc.arg(file_name),sqlc.arg(file_hash));

-- name: VerifyDefectChecks :execrows
update defect_checks c set verified_at=now() where element_id=sqlc.arg(element)::uuid and verified_at is null and (member_id=sqlc.arg(member)::uuid or sqlc.arg(admin)::boolean)
 and (item_id is null or exists(select from test_set_items i join test_sets original on original.id=i.test_set_id
 join test_set_items proof on proof.test_case_id=i.test_case_id and proof.variant=i.variant
 join test_sets s on proof.test_set_id=s.id and s.project_element_id=original.project_element_id
 join shared_defects d on d.element_id=c.element_id and d.application_id=s.application_element_id
 join test_runs r on r.item_id=proof.id and r.status='passed' and r.tester_member_id=c.member_id and r.completed_at>=d.available_at
 where i.id=c.item_id and proof.status='passed' and s.release=d.version and s.environment=d.environment));

-- name: ReopenDefectChecks :exec
update defect_checks set verified_at=null where element_id=sqlc.arg(element)::uuid;

-- name: ChangeDefectStage :execrows
update shared_defects set stage=case when sqlc.arg(stage)::text='verified' and exists(
 select from defect_checks where element_id=sqlc.arg(element)::uuid and verified_at is null) then 'available' else sqlc.arg(stage)::text end,
 available_at=case when sqlc.arg(stage)::text='available' then now() else available_at end, version=case when sqlc.arg(stage)::text='available' then sqlc.arg(version) else version end,environment=case when sqlc.arg(stage)::text='available' then sqlc.arg(environment) else environment end,
 revision=revision+1,updated_at=now() where element_id=sqlc.arg(element)::uuid and revision=sqlc.arg(revision);

-- name: DefectAudience :one
select array(select distinct person::text from shared_defects d join org_units t on t.id=d.team_id
 cross join lateral (select t.manager_id person union select member_id from defect_checks where element_id=d.element_id
 union select d.reporter_id) r where d.element_id=sqlc.arg(element)::uuid and person<>sqlc.arg(actor)::uuid
 and (program_team_access(t.id,person) or exists(select from program_duties(person) a
 where a.program_id=d.program_id and duty in ('coordinate','business','test'))));
