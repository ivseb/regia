-- name: FindAutomaticCycle :one
select id from test_sets where origin = 'native' and source_key = $1;

-- name: InsertAutomaticCycle :one
insert into test_sets (tenant_id, id, origin, source_key, name, status, release, environment, change_number,
					application_element_id, automated, created_by, starts_on)
				values (app_tenant(), gen_random_uuid(), 'native', $1, $2, 'open', $3, $4, $5, sqlc.arg(application_id)::uuid, true, sqlc.narg(created_by)::uuid, current_date) returning id;

-- name: SetCycleURL :exec
update test_sets set url = '/test/cycles/' || id where id = $1;

-- name: KnownAutomationCases :many
select x.automation_key, e.id, e.ref, e.title from ext_test_case x
			join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
			where x.application_id = sqlc.arg(application_id)::uuid and x.automation_key = any(sqlc.arg(keys)::text[]);

-- name: InsertAutomatedCase :exec
insert into ext_test_case (tenant_id, element_id, folder_id, application_id, kind, automation_key)
					values (app_tenant(), sqlc.arg(element_id)::uuid, sqlc.arg(folder_id)::uuid, sqlc.arg(application_id)::uuid, 'automated', sqlc.arg(automation_key)::text);

-- name: UpsertJunitItem :one
insert into test_set_items (tenant_id, id, test_set_id, source_key, test_case_id, test_key, test_name, status, raw_status, last_run_at, position)
				values (app_tenant(), gen_random_uuid(), sqlc.arg(cycle_id)::uuid, sqlc.arg(case_id)::uuid::text, sqlc.arg(case_id)::uuid, sqlc.arg(test_key)::text, left(sqlc.arg(test_name)::text, 300), sqlc.arg(status)::text, sqlc.arg(status)::text, sqlc.arg(at)::pg_catalog.timestamptz, sqlc.arg(position)::int)
				on conflict (tenant_id, test_set_id, source_key) do update set
					status = case when test_set_items.last_run_at is null or excluded.last_run_at >= test_set_items.last_run_at then excluded.status else test_set_items.status end,
					raw_status = case when test_set_items.last_run_at is null or excluded.last_run_at >= test_set_items.last_run_at then excluded.raw_status else test_set_items.raw_status end,
					last_run_at = greatest(test_set_items.last_run_at, excluded.last_run_at), updated_at = now()
				returning id;

-- name: InsertJunitRun :execrows
insert into test_runs (tenant_id, id, origin, source_key, test_set_id, item_id, test_case_id, case_version, test_key, name,
					status, raw_status, executed_at, started_at, completed_at, duration_seconds, environment, tester_member_id, notes)
				values (app_tenant(), gen_random_uuid(), 'native', sqlc.arg(source_key)::text, sqlc.arg(cycle_id)::uuid, sqlc.arg(item_id)::uuid, sqlc.arg(case_id)::uuid, 1, sqlc.arg(test_key)::text, left(sqlc.arg(test_name)::text, 300), sqlc.arg(status)::text, sqlc.arg(status)::text, sqlc.arg(at)::pg_catalog.timestamptz, sqlc.arg(at)::pg_catalog.timestamptz, now(), sqlc.narg(duration)::int, sqlc.arg(environment)::text, sqlc.narg(member_id)::uuid, sqlc.arg(notes)::text)
				on conflict (tenant_id, origin, source_key) do nothing;

-- name: DefaultJunitSpace :one
select (case when true then coalesce(
					(select junit_space_id from testing_settings),
					(select e.space_id from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
					 where x.application_id = sqlc.arg(application_id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) group by e.space_id order by count(*) desc limit 1),
					(select sp.id from spaces sp join space_types st on st.tenant_id = sp.tenant_id and st.space_id = sp.id
					 join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
					 where t.key = 'story' and sp.kind = 'project' and not sp.archived order by sp.created_at limit 1))::text end) as space_id;

-- name: FindFolderByName :one
select id from test_folders where space_id = sqlc.arg(space_id)::uuid and parent_id is not distinct from sqlc.narg(parent_id)::uuid and lower(name) = lower(sqlc.arg(name)::text);

-- name: InsertFolderLast :one
insert into test_folders (tenant_id, space_id, parent_id, name, position) values (app_tenant(), sqlc.arg(space_id)::uuid, sqlc.narg(parent_id)::uuid, sqlc.arg(name)::text,
					(select coalesce(max(position) + 1, 0) from test_folders where space_id = sqlc.arg(space_id)::uuid and parent_id is not distinct from sqlc.narg(parent_id)::uuid)) returning id;
