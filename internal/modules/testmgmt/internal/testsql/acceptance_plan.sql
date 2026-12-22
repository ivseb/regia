-- name: LockAcceptanceCycle :one
select project_element_id::text as project_id from test_sets where id = $1 and origin='native' and cycle_kind='acceptance'
 and application_element_id is not null and release<>'' and project_element_id is not null for update;

-- name: UpsertAcceptancePlan :execrows
insert into acceptance_plans(tenant_id,anchor_id,final_member_id,final_body_id,condition_days,warning_days)
 select app_tenant(),sqlc.arg(anchor_id)::uuid,sqlc.narg(final_member)::uuid,sqlc.narg(final_body)::uuid,sqlc.arg(days)::int,coalesce(sqlc.narg(warning_days)::int,7)
 where (sqlc.arg(revision)::int=0 or exists(select from acceptance_plans where anchor_id=sqlc.arg(anchor_id)::uuid and revision=sqlc.arg(revision)::int))
 and exists(select from test_sets where id=sqlc.arg(anchor_id)::uuid and acceptance_status in ('none','rejected'))
 on conflict(tenant_id,anchor_id) do update set delegated=false,warning_days=excluded.warning_days, final_member_id=sqlc.narg(final_member)::uuid,final_body_id=sqlc.narg(final_body)::uuid,condition_days=sqlc.arg(days)::int,revision=acceptance_plans.revision+1
 where acceptance_plans.revision=sqlc.arg(revision)::int;

-- name: DeleteAcceptanceTargets :exec
delete from acceptance_targets where anchor_id=$1;

-- name: DeleteAcceptanceRequirements :exec
delete from acceptance_requirements where anchor_id=$1;

-- name: AddAcceptanceRequirement :exec
insert into acceptance_requirements values(app_tenant(),sqlc.arg(anchor_id)::uuid,sqlc.arg(requirement_id)::uuid) on conflict do nothing;

-- name: AssignAcceptanceTarget :execrows
insert into acceptance_targets(tenant_id,anchor_id,program_id,cycle_id,signer_id,mandatory)
 select app_tenant(),a.id,w.id,sqlc.narg(cycle_id)::uuid,m.id,sqlc.arg(mandatory)::bool from test_sets a join org_units w on w.id=sqlc.arg(program_id)::uuid and w.kind='program' and not w.archived
 join members m on m.id=sqlc.arg(signer_id)::uuid and m.status='active' where a.id=sqlc.arg(anchor_id)::uuid and (sqlc.narg(cycle_id)::uuid is null or exists(
 select from test_sets s where s.id=sqlc.narg(cycle_id)::uuid and s.project_element_id=a.project_element_id and s.application_element_id=a.application_element_id
 and lower(s.release)=lower(a.release) and s.change_number=a.change_number and s.cycle_kind='acceptance' and s.origin='native'
 and s.acceptance_status in ('none','rejected') and not exists(select from acceptance_targets where cycle_id=s.id and anchor_id<>a.id)));

-- name: AcceptancePlanDocument :one
with anchor as (select coalesce((select anchor_id from acceptance_targets where cycle_id=sqlc.arg(cycle_id)::uuid limit 1),sqlc.arg(cycle_id)::uuid) id)
 select json_build_object('anchor',a.id,'revision',coalesce(p.revision,0),'days',coalesce(p.condition_days,0),'warning_days',coalesce(p.warning_days,7),
 'final_member',coalesce(p.final_member_id::text,''),'final_body',coalesce(p.final_body_id::text,''),
 'programs',array(select json_build_object('id',id,'name',name,'owner',manager_id) from org_units where kind='program' and not archived order by name),
 'members',array(select json_build_object('id',id,'name',display_name) from members where status='active' order by display_name),
 'bodies',array(select json_build_object('id',id,'name',name) from governance_bodies where not archived order by name),
 'cycles',array(select json_build_object('id',s.id,'name',s.name) from test_sets s where s.project_element_id=a.project_element_id
 and s.application_element_id=a.application_element_id and lower(s.release)=lower(a.release) and s.change_number=a.change_number
 and s.cycle_kind='acceptance' and s.origin='native' order by s.name),
 'targets',array(select json_build_object('program',t.program_id,'signer',t.signer_id,'mandatory',t.mandatory,'cycle',coalesce(t.cycle_id::text,''),
 'status',coalesce(s.acceptance_status,'missing')) from acceptance_targets t left join test_sets s on s.id=t.cycle_id where t.anchor_id=a.id order by t.program_id),
 'requirements',array(select e.ref from acceptance_requirements q join elements e on e.id=q.requirement_id where q.anchor_id=a.id),
 'uncovered',acceptance_uncovered(a.id),
 'defects',array(select json_build_object('id',d.id,'name',d.summary) from test_defects d where sqlc.arg(cycle_id)::uuid=any(d.test_set_ids) and d.open and severity in ('medium','low')),
 'conditions',array(select json_build_object('id',c.id,'name',d.summary,'owner',c.owner_id,'verifier',c.verifier_id,'due',c.due_on,'closed',c.closed_at is not null,'rationale',c.rationale,'target',c.target_version)
 from acceptance_conditions c join test_defects d on d.id=c.defect_id where c.cycle_id=sqlc.arg(cycle_id)::uuid))::json as document
 from anchor v join test_sets a on a.id=v.id left join acceptance_plans p on p.anchor_id=a.id;

-- name: AcceptanceApprovalShape :one
select p.anchor_id::text as anchor_id,coalesce(p.final_member_id::text,'')::text as final_member,coalesce(p.final_body_id::text,'')::text as final_body,
 array(select distinct t.signer_id::text from acceptance_targets t where t.cycle_id=sqlc.arg(cycle_id)::uuid and (t.mandatory or not exists(select from acceptance_targets r where r.cycle_id=sqlc.arg(cycle_id)::uuid and r.mandatory)) order by 1)::text[] as signers,
 (acceptance_uncovered(p.anchor_id) or (p.anchor_id=sqlc.arg(cycle_id)::uuid and (p.final_member_id is not null or p.final_body_id is not null) and
 exists(select from acceptance_gaps(p.anchor_id) g join acceptance_targets t on t.anchor_id=p.anchor_id and t.program_id=g.program_id where t.cycle_id is distinct from sqlc.arg(cycle_id)::uuid)))::bool as blocked
 from acceptance_plans p join acceptance_targets x on x.anchor_id=p.anchor_id where x.cycle_id=sqlc.arg(cycle_id)::uuid limit 1;

-- name: PlanHasLockedCycles :one
select exists(select from acceptance_targets t join test_sets s on s.id=t.cycle_id
 where t.anchor_id=$1 and s.acceptance_status in ('signed','requested'));

-- name: BumpPlanRevision :execrows
update acceptance_plans set revision=revision+1 where anchor_id=sqlc.arg(anchor_id)::uuid and revision=sqlc.arg(revision)::int
 and final_member_id is not distinct from sqlc.narg(final_member)::uuid and final_body_id is not distinct from sqlc.narg(final_body)::uuid and condition_days=sqlc.arg(days)::int and warning_days=coalesce(sqlc.narg(warning_days)::int,7)
 and (select count(*) from acceptance_targets where anchor_id=sqlc.arg(anchor_id)::uuid)=sqlc.arg(target_count)::bigint
 and array(select e.ref::text from acceptance_requirements q join elements e on e.id=q.requirement_id where q.anchor_id=sqlc.arg(anchor_id)::uuid order by 1)
 =array(select unnest(sqlc.arg(requirements)::text[]) order by 1);

-- name: TargetCycle :one
select coalesce(cycle_id::text,'')::text from acceptance_targets where anchor_id=sqlc.arg(anchor_id)::uuid and program_id=sqlc.arg(program_id)::uuid and signer_id=sqlc.arg(signer_id)::uuid and mandatory=sqlc.arg(mandatory)::bool;

-- name: DeleteProgramTarget :exec
delete from acceptance_targets where anchor_id=$1 and program_id=$2;
