-- name: RunActorScope :one
select coalesce(i.assignee_id=sqlc.arg(member_id)::uuid,false)::bool as assigned,exists(
 select from acceptance_targets t join program_duties(sqlc.arg(member_id)::uuid) d on t.program_id=d.program_id
 where t.cycle_id=i.test_set_id and d.duty in ('test','business','coordinate'))::bool as local,
 (i.assignee_id is null and not exists(select from acceptance_targets where cycle_id=i.test_set_id))::bool as free
 from test_set_items i where i.id=case when sqlc.arg(by_run)::bool then (select item_id from test_runs where id::text=sqlc.arg(id)::text) else
 (select id from test_set_items where id::text=sqlc.arg(id)::text) end;

-- name: ShareStepBug :exec
insert into shared_defects(tenant_id,element_id,program_id,application_id,team_id,reporter_id,request_id,ref,headline,observed,expected,impact,urgency,severity,origin,version,environment)
 select app_tenant(),d.element_id,x.program_id,x.application_id,x.team_id,sqlc.arg(member_id)::uuid,gen_random_uuid(),b.ref,b.title,sqlc.arg(observed)::text,sqlc.arg(expected)::text,'','',
 case when d.severity in ('high','critical','medium','low') then d.severity else 'high' end,'acceptance',s.release,s.environment
 from test_sets s join program_applications x on x.application_id=s.application_element_id
 join org_units t on t.id=x.team_id and not t.archived
 join elements b on b.id=sqlc.arg(bug_id)::uuid and b.space_id=t.space_id
 join test_defects d on d.element_id=b.id
 join test_set_items i on i.id=sqlc.arg(item_id)::uuid and i.test_set_id=s.id
 join elements e on e.id=i.test_case_id and e.confidential_root_id is null
 join elements pr on pr.id=s.project_element_id and pr.confidential_root_id is null
 join elements app on app.id=x.application_id and app.confidential_root_id is null
 join acceptance_targets at on at.cycle_id=s.id and at.program_id=x.program_id
 join program_duties(sqlc.arg(member_id)::uuid) g on g.program_id=x.program_id and g.duty in ('business','test','coordinate')
 where s.id=sqlc.arg(cycle_id)::uuid and s.cycle_kind='acceptance' order by x.program_id limit 1
 on conflict do nothing;

-- name: TrackDefectCycle :exec
update test_defects set test_set_ids=array_append(test_set_ids,sqlc.arg(cycle_id)::uuid) where element_id=sqlc.arg(bug_id)::uuid and not sqlc.arg(cycle_id)::uuid=any(test_set_ids);

-- name: AddDefectCheck :exec
insert into defect_checks(tenant_id,element_id,member_id,item_id)
 select app_tenant(),d.element_id,coalesce(i.assignee_id,sqlc.arg(member_id)::uuid),i.id from shared_defects d
 join test_set_items i on i.id=sqlc.arg(item_id)::uuid where d.element_id=sqlc.arg(bug_id)::uuid and not d.hidden on conflict do nothing;

-- name: CycleIsLocked :one
select acceptance_status in ('requested','signed') from test_sets where id=$1 for update;
