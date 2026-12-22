-- name: GetRun :one
select r.id::text as id, r.origin, r.status, r.completed_at, r.test_case_id as case_id, c.ref as case_key, coalesce(c.title, r.name) as case_title,
			r.case_version, coalesce(rev.preconditions, x.preconditions, '')::text as preconditions, r.item_id, coalesce(m.display_name, r.tester, '')::text as tester, r.started_at, r.executed_at,
			r.duration_seconds, r.notes, r.url, r.links, s.id as cycle_id, coalesce(s.name, '')::text as cycle_name, coalesce(s.release, '')::text as cycle_version,
			coalesce(s.environment, r.environment)::text as cycle_environment, coalesce(s.change_number, '')::text as cycle_change,
			coalesce(a.title, '')::text as cycle_application, r.variant
		from test_runs r
		left join elements c on c.tenant_id = r.tenant_id and c.id = r.test_case_id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
		left join spaces sc on sc.tenant_id = c.tenant_id and sc.id = c.space_id
		left join ext_test_case x on x.tenant_id = c.tenant_id and x.element_id = c.id
		left join test_case_versions rev on rev.tenant_id=r.tenant_id and rev.case_id=c.id and rev.version=r.case_version
        left join members m on m.tenant_id = r.tenant_id and m.id = r.tester_member_id
		left join test_sets s on s.tenant_id = r.tenant_id and s.id = r.test_set_id
		left join elements a on (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id)) and a.tenant_id = s.tenant_id and a.id = s.application_element_id
		where r.id::text = sqlc.arg(id)::text and r.origin in ('native', 'import');

-- name: GetRunSteps :many
select rs.position, rs.action, rs.expected, rs.data, rs.status, rs.actual, rs.bug_id, case when b.ref is null and sd.ref is null then null else coalesce(b.ref,sd.ref) end as bug_key, case when b.title is null and sd.headline is null then null else coalesce(b.title,sd.headline) end as bug_title, rs.executed_at
		from test_run_steps rs
 left join shared_defects sd on sd.element_id=rs.bug_id and not sd.hidden and (sd.reporter_id=sqlc.arg(member_id)::uuid or exists(select from defect_checks where element_id=sd.element_id and member_id=sqlc.arg(member_id)::uuid))
 left join elements b on b.tenant_id = rs.tenant_id and b.id = rs.bug_id and b.deleted_at is null and (b.confidential_root_id is null or conf_viewer_ok(b.confidential_root_id))
		left join spaces sp on sp.tenant_id = b.tenant_id and sp.id = b.space_id
		where rs.run_id = sqlc.arg(run_id)::uuid order by rs.position;

-- name: LockItem :exec
select 1 from test_set_items where id = $1 for update;

-- name: OpenRunOfItem :one
select id::text from test_runs where item_id = $1 and origin = 'native' and completed_at is null order by started_at desc limit 1;

-- name: ItemRunInfo :one
select i.test_case_id, i.test_key, i.test_name, s.environment, i.variant from test_set_items i
		join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id where i.id = $1;

-- name: InsertRun :one
insert into test_runs (tenant_id, id, origin, source_key, test_set_id, item_id, test_case_id, case_version, test_key, name,
			status, environment, tester_member_id, started_at,variant)
		values (app_tenant(), gen_random_uuid(), 'native', gen_random_uuid()::text, sqlc.arg(cycle_id)::uuid, sqlc.arg(item_id)::uuid, sqlc.arg(case_id)::uuid, sqlc.arg(case_version)::int, sqlc.arg(test_key)::text, sqlc.arg(name)::text, 'not_completed', sqlc.arg(environment)::text, sqlc.narg(member_id)::uuid, now(), sqlc.arg(variant)::text)
		returning id::text;

-- name: SetRunSourceKey :exec
update test_runs set source_key = id::text where id = $1;

-- name: InsertRunStep :exec
insert into test_run_steps (tenant_id, run_id, position, action, expected, data) values (app_tenant(), sqlc.arg(run_id)::uuid, sqlc.arg(position)::int, sqlc.arg(action)::text, sqlc.arg(expected)::text, sqlc.arg(data)::text);

-- name: StartItem :exec
update test_set_items set status = case when status in ('no_run') then 'not_completed' else status end, updated_at = now() where id = $1;

-- name: LockRun :exec
select 1 from test_runs where id::text = $1 for update;

-- name: RecordStep :exec
update test_run_steps set status = coalesce(nullif(sqlc.arg(status)::text, ''), status), actual = coalesce(sqlc.narg(actual)::text, actual),
			executed_at = case when nullif(sqlc.arg(status)::text, '') is null then executed_at else now() end
		where run_id = sqlc.arg(run_id)::uuid and position = sqlc.arg(position)::int;

-- name: FinishRun :exec
update test_runs set status = sqlc.arg(status)::text, raw_status = sqlc.arg(status)::text, notes = sqlc.arg(notes)::text, completed_at = now(), executed_at = now(),
			duration_seconds = greatest(0, extract(epoch from now() - coalesce(started_at, now()))::int), updated_at = now()
		where id = sqlc.arg(id)::uuid;

-- name: FinishItem :exec
update test_set_items set status = sqlc.arg(status)::text, raw_status = sqlc.arg(status)::text, last_run_at = now(), updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: DeleteRun :exec
delete from test_runs where id = $1;

-- name: RevertItemStatus :exec
update test_set_items i set status = coalesce((select r.status from test_runs r where r.item_id = i.id and r.completed_at is not null
				order by r.completed_at desc limit 1), 'no_run'), updated_at = now() where i.id = $1;
