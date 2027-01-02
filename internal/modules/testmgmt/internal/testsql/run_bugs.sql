-- name: ListBugSpaces :many
select sp.id::text as id, sp.key from spaces sp join space_types st on st.tenant_id = sp.tenant_id and st.space_id = sp.id
		join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
		where t.key = 'bug' and not sp.archived
		order by (sp.id = (select space_id from elements where id::text = sqlc.arg(case_id)::text)) desc, sp.key;

-- name: ElementSpace :one
select space_id::text from elements where id=$1;

-- name: BugPriorityOptions :many
select o.name from field_defs f join options o on o.tenant_id = f.tenant_id and o.option_set_id = f.option_set_id
		where f.key = 'priorita' and not o.archived order by o.ordinal, o.name;

-- name: LinkStepBug :exec
update test_run_steps set bug_id = sqlc.arg(bug_id)::uuid,
			status = case when sqlc.arg(in_progress)::bool and status in ('no_run', 'passed') then 'failed' else status end,
			executed_at = coalesce(executed_at, now()) where run_id = sqlc.arg(run_id)::uuid and position = sqlc.arg(position)::int;

-- name: LinkCaseToTarget :exec
insert into relations (tenant_id, type_id, source_id, target_id, created_by)
			select app_tenant(), id, sqlc.arg(source_id)::uuid, sqlc.arg(target_id)::uuid, sqlc.narg(member_id)::uuid from relation_types where key = sqlc.arg(relation)::text on conflict do nothing;

-- name: BugPriorityName :one
select o.name from options o where o.id::text = (select fields->>'priorita' from elements where id = $1);

-- name: InsertNativeDefect :exec
insert into test_defects (tenant_id, id, origin, source_key, external_id, project, summary, status, open, severity, raw_severity,
			test_set_ids, change_numbers, element_id, source_updated_at)
		values (app_tenant(), gen_random_uuid(), 'native', sqlc.arg(bug_id)::uuid::text, sqlc.arg(external_id)::text, sqlc.arg(project)::text, left(sqlc.arg(summary)::text, 300), sqlc.arg(status)::text, true, test_defect_severity(sqlc.arg(priority)::text), left(sqlc.arg(priority)::text, 60), sqlc.arg(test_set_ids)::uuid[], sqlc.arg(change_numbers)::text[], sqlc.arg(bug_id)::uuid, now());

-- name: SetDefectSeverity :exec
update test_defects set severity=sqlc.arg(severity)::text,raw_severity=sqlc.arg(severity)::text where element_id=sqlc.arg(element_id)::uuid;

-- name: UnlinkStepBug :exec
update test_run_steps set bug_id = null where run_id = $1 and position = $2;

-- name: UnlinkCaseFromBug :exec
delete from relations r using relation_types rt
			where rt.key = sqlc.arg(relation)::text and rt.tenant_id = r.tenant_id and rt.id = r.type_id and r.source_id = sqlc.arg(case_id)::uuid and r.target_id = sqlc.arg(bug_id)::uuid
			and not exists (select 1 from test_run_steps rs join test_runs tr on tr.tenant_id = rs.tenant_id and tr.id = rs.run_id
				where rs.bug_id = sqlc.arg(bug_id)::uuid and tr.test_case_id = sqlc.arg(case_id)::uuid);

-- name: ListCaseRuns :many
select r.id::text as id, r.origin, r.status, (r.origin = 'native' and r.completed_at is null)::bool as in_progress, coalesce(s.name, '')::text as cycle, s.id as cycle_id,
			coalesce(s.release, '')::text as version, coalesce(nullif(r.environment, ''), s.environment, '')::text as environment, coalesce(m.display_name, r.tester, '')::text as tester, coalesce(r.executed_at, r.started_at) as executed_at, r.case_version, r.variant
		from test_runs r
		left join test_sets s on s.tenant_id = r.tenant_id and s.id = r.test_set_id
		left join members m on m.tenant_id = r.tenant_id and m.id = r.tester_member_id
		where r.test_case_id = sqlc.arg(case_id)::uuid order by coalesce(r.executed_at, r.started_at) desc nulls last, r.id desc
		limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;

-- name: CountCaseRuns :one
select count(*) from test_runs where test_case_id = sqlc.arg(case_id)::uuid;

-- name: ListMyItems :many
select i.id::text as id, i.test_case_id as case_id, i.test_key, (i.test_name || case when i.variant='' then '' else ' · '||i.variant end)::text as test_name, i.status,
			case when true then (select r.id::text from test_runs r where r.item_id = i.id and r.completed_at is null and r.origin = 'native' limit 1) end as open_run_id,
			s.id::text as cycle_id, s.name, s.release, s.environment, s.change_number
		from test_set_items i join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id
		where s.origin = 'native' and s.status = 'open' and i.assignee_id = sqlc.narg(member_id)::uuid and i.status in ('no_run', 'not_completed', 'blocked')
		order by s.starts_on nulls last, s.name, i.position, i.id;

