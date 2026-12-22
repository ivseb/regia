-- name: AdvanceConditionNotices :many
with due as (
 select c.id,case when c.due_on<sqlc.arg(today)::date then 3 when c.due_on=sqlc.arg(today)::date then 2 else 1 end as level
 from acceptance_conditions c join test_sets s on s.id=c.cycle_id
 where c.closed_at is null and c.notice_level<3 and s.acceptance_status='signed'
 and exists(select from acceptance_targets t join acceptance_plans p on p.anchor_id=t.anchor_id
 where t.cycle_id=c.cycle_id and c.due_on<=sqlc.arg(today)::date+p.warning_days)
 ), advanced as (
 update acceptance_conditions c set notice_level=d.level from due d
 where c.id=d.id and c.notice_level<d.level and c.closed_at is null
 returning c.id,c.owner_id,c.verifier_id,c.cycle_id,c.notice_level
 )
 select a.id::text as id, a.notice_level::int as notice_level, array(select distinct m.id::text from members m where m.status='active'
 and (m.access_until is null or m.access_until>now()) and
 (m.id in (a.owner_id,a.verifier_id) or (a.notice_level=3 and exists(
 select from acceptance_targets t join org_units w on w.id=t.program_id
 where t.cycle_id=a.cycle_id and w.manager_id=m.id and not w.archived
 and (w.expires_on is null or w.expires_on>=sqlc.arg(today)::date)))))::text[] as people
 from advanced a;

-- name: ActiveTenantIDs :many
select id::text from tenants where status='active';

-- name: CurrentDate :one
select current_date::date;

-- name: ProposeCondition :execrows
insert into acceptance_conditions(tenant_id,cycle_id,defect_id,owner_id,verifier_id,rationale,workaround,target_version,due_on)
 select app_tenant(),s.id,d.id,sqlc.arg(owner_id)::uuid,sqlc.arg(verifier_id)::uuid,sqlc.arg(rationale)::text,sqlc.arg(workaround)::text,sqlc.arg(version)::text,sqlc.arg(due)::text::date from test_sets s
 join test_defects d on d.id=sqlc.arg(defect_id)::uuid and s.id=any(d.test_set_ids) and d.open and d.severity in ('medium','low')
 join members o on o.id=sqlc.arg(owner_id)::uuid and o.status='active' join members v on v.id=sqlc.arg(verifier_id)::uuid and v.status='active'
 where s.id=sqlc.arg(cycle_id)::uuid and s.acceptance_status in ('none','rejected') and exists(select from acceptance_targets t
 join acceptance_plans p on p.anchor_id=t.anchor_id where t.cycle_id=s.id and t.mandatory and p.condition_days>0
 and sqlc.arg(due)::text::date between current_date and current_date+p.condition_days)
 on conflict (tenant_id,cycle_id,defect_id) do update set owner_id=sqlc.arg(owner_id)::uuid,verifier_id=sqlc.arg(verifier_id)::uuid,rationale=sqlc.arg(rationale)::text,workaround=sqlc.arg(workaround)::text,
 target_version=sqlc.arg(version)::text,due_on=sqlc.arg(due)::text::date,notice_level=0,renewed=acceptance_conditions.renewed+1 where acceptance_conditions.closed_at is null;

-- name: CloseCondition :execrows
update acceptance_conditions c set evidence=sqlc.arg(evidence)::text,closed_at=now() from test_defects d
 where c.id=sqlc.arg(id)::uuid and c.cycle_id=sqlc.arg(cycle_id)::uuid and c.closed_at is null and d.id=c.defect_id and not d.open and (c.verifier_id=sqlc.arg(member_id)::uuid or sqlc.arg(is_admin)::bool)
 and exists(select from test_sets s where s.id=c.cycle_id and s.acceptance_status='signed')
 and (exists(select from shared_defects b where b.element_id=d.element_id and b.stage='verified' and b.version=c.target_version)
 or exists(select from test_run_steps rs join test_runs r on r.id=rs.run_id join test_set_items i on i.test_case_id=r.test_case_id
 join test_sets s on s.id=i.test_set_id where rs.bug_id=d.element_id and i.status='passed' and s.release=c.target_version and i.last_run_at>r.started_at));

-- name: ConditionReadiness :one
with residuals as (
 select d.id,d.element_id,d.severity,c.due_on,c.closed_at from test_defects d
 left join acceptance_conditions c on c.defect_id=d.id and c.cycle_id=sqlc.arg(cycle_id)::uuid
 where sqlc.arg(cycle_id)::uuid=any(d.test_set_ids) and d.open
 ) select exists(select from acceptance_targets where cycle_id=sqlc.arg(cycle_id)::uuid) as configured,
 (not exists(select from residuals where severity not in ('low','medium') or due_on is null or due_on<current_date or closed_at is not null)
 and not exists(select from acceptance_conditions where cycle_id=sqlc.arg(cycle_id)::uuid and closed_at is null and due_on<current_date)
 and not exists(select from test_set_items i where i.test_set_id=sqlc.arg(cycle_id)::uuid and (i.status in ('blocked','no_run','not_completed') or
 (i.status='failed' and not exists(select from test_runs r join test_run_steps rs on rs.run_id=r.id
 join residuals d on d.element_id=rs.bug_id where r.item_id=i.id and r.id=(select last.id from test_runs last where last.item_id=i.id
 and last.completed_at is not null order by last.completed_at desc limit 1)))))
 and not exists(select from acceptance_targets t where t.cycle_id=sqlc.arg(cycle_id)::uuid and acceptance_uncovered(t.anchor_id)))::bool as ready;

-- name: ConditionSnapshot :one
select coalesce(json_agg(x),'[]')::json as snapshot from (
 select d.external_id as ref,c.rationale,c.workaround,c.target_version,c.due_on,o.display_name as owner,v.display_name as verifier
 from acceptance_conditions c join members o on o.id=c.owner_id join members v on v.id=c.verifier_id
 join test_defects d on d.id=c.defect_id where (c.cycle_id=sqlc.arg(cycle_id)::uuid or exists(select from acceptance_plans p join acceptance_targets t on t.anchor_id=p.anchor_id
 where p.anchor_id=sqlc.arg(cycle_id)::uuid and t.mandatory and t.cycle_id=c.cycle_id and num_nonnulls(p.final_body_id,p.final_member_id)>0))
 and c.closed_at is null and d.open order by c.id)x;

-- name: ConditionDeadlines :many
select c.id::text as id,d.external_id,d.summary,c.due_on,c.owner_id::text as owner_id,o.display_name,s.id::text as cycle_id
 from acceptance_conditions c join test_sets s on s.id=c.cycle_id join members o on o.id=c.owner_id
 join elements e on e.id=s.project_element_id and conf_viewer_ok(e.confidential_root_id)
 join test_defects d on d.id=c.defect_id where s.acceptance_status='signed' and c.closed_at is null
 and (sqlc.arg(is_admin)::bool or c.owner_id=sqlc.arg(member_id)::uuid or c.verifier_id=sqlc.arg(member_id)::uuid or s.acceptance_signed_by=sqlc.arg(member_id)::uuid or (c.due_on<current_date and exists(
 select from acceptance_targets t join program_duties(sqlc.arg(member_id)::uuid) a on a.program_id=t.program_id and a.duty='coordinate'
 join org_units w on w.id=t.program_id where t.cycle_id=c.cycle_id and w.manager_id=sqlc.arg(member_id)::uuid)));

-- name: LockCycleForCondition :one
select project_element_id::text as project_id, acceptance_status, exists(select from acceptance_conditions
 where cycle_id=sqlc.arg(cycle_id)::uuid and defect_id=sqlc.arg(defect_id)::uuid and closed_at is null)::bool as renewing from test_sets where id=sqlc.arg(cycle_id)::uuid and project_element_id is not null for update;

-- name: DecisionViewer :one
select set_config('app.viewer',m.id::text,true) from approval_requests r
 join members m on m.id=r.requested_by and m.status='active'
 where r.id=$1 and (m.access_until is null or m.access_until>now());

-- name: HasPendingFinalGaps :one
select exists(select from acceptance_plans p cross join lateral acceptance_gaps(p.anchor_id) g
 join acceptance_targets t on t.program_id=g.program_id and t.anchor_id=sqlc.arg(cycle_id)::uuid where p.anchor_id=sqlc.arg(cycle_id)::uuid and t.cycle_id is distinct from sqlc.arg(cycle_id)::uuid
 and num_nonnulls(p.final_body_id,p.final_member_id)>0)::bool;
