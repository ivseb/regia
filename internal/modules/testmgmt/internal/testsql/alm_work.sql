-- name: SaveImportProgress :one
update alm_imports set phase = sqlc.arg(phase)::text, counts = sqlc.arg(counts)::jsonb where id = sqlc.arg(id)::uuid returning status;

-- name: StartImportRun :one
update alm_imports set status = 'running', started_at = coalesce(started_at, now()) where id = $1 and status in ('queued', 'running')
			returning integration_id::text as integration_id, domain, project, space_id::text as space_id, application_id, options;

-- name: FinishImport :exec
update alm_imports set status = case when status = 'cancelled' then 'cancelled' else sqlc.arg(status)::text end, error = left(sqlc.arg(message)::text, 2000), counts = sqlc.arg(counts)::jsonb,
				phase = '', finished_at = now() where id = sqlc.arg(id)::uuid;

-- name: ImportedFolderByKey :one
select id::text from test_folders where source_key = $1;

-- name: FolderByNameAt :one
select id::text from test_folders where space_id = sqlc.arg(space_id)::uuid and parent_id is not distinct from sqlc.narg(parent_id)::uuid and lower(name) = lower(sqlc.arg(name)::text);

-- name: AdoptFolder :exec
update test_folders set source_key = sqlc.arg(source_key)::text where id = sqlc.arg(id)::uuid and source_key = '';

-- name: InsertImportedFolder :one
insert into test_folders (tenant_id, space_id, parent_id, name, position, source_key)
					values (app_tenant(), sqlc.arg(space_id)::uuid, sqlc.narg(parent_id)::uuid, sqlc.arg(name)::text,
					(select coalesce(max(position) + 1, 0) from test_folders where space_id = sqlc.arg(space_id)::uuid and parent_id is not distinct from sqlc.narg(parent_id)::uuid), sqlc.arg(source_key)::text)
					returning id::text;

-- name: ImportedCaseByKey :one
select e.id::text as id, e.ref, e.title from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
			join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where x.source_key = $1 and e.deleted_at is null;

-- name: InsertImportedCaseExt :exec
insert into ext_test_case (tenant_id, element_id, folder_id, application_id, kind, source_key)
			values (app_tenant(), sqlc.arg(id)::uuid, sqlc.narg(folder_id)::uuid, sqlc.narg(application_id)::uuid, sqlc.arg(kind)::text, sqlc.arg(source_key)::text);

-- name: CaseStepsState :one
select steps, steps_version from ext_test_case where element_id = $1;

-- name: SetCaseStepsRaw :exec
update ext_test_case set steps = sqlc.arg(steps)::jsonb where element_id = sqlc.arg(id)::uuid;

-- name: UpsertCaseVersionSteps :exec
insert into test_case_versions (tenant_id, case_id, version, preconditions, steps, created_by)
			values (app_tenant(), sqlc.arg(case_id)::uuid, sqlc.arg(version)::int, '', sqlc.arg(steps)::jsonb, sqlc.narg(created_by)::uuid) on conflict (tenant_id, case_id, version) do update set steps = excluded.steps;

-- name: UpsertImportedSet :one
-- Un ciclo a cui si è dato un tipo ha la consegna indicata in Regia: change e applicazione non si riscrivono.
insert into test_sets (tenant_id, id, origin, source_key, external_id, project, name, folder, status, change_number,
				application_element_id, url, source_updated_at)
			values (app_tenant(), gen_random_uuid(), 'import', sqlc.arg(source_key)::text, sqlc.arg(external_id)::text, sqlc.arg(project)::text, sqlc.arg(name)::text, left(sqlc.arg(folder)::text, 500), 'closed', sqlc.arg(change_number)::text, sqlc.narg(application_id)::uuid, sqlc.arg(url)::text, now())
			on conflict (tenant_id, origin, source_key) do update set name = excluded.name, folder = excluded.folder,
				change_number = case when test_sets.cycle_kind is null then excluded.change_number else test_sets.change_number end,
				application_element_id = case when test_sets.cycle_kind is null then coalesce(excluded.application_element_id, test_sets.application_element_id) else test_sets.application_element_id end, updated_at = now()
			returning id::text as id, (acceptance_status in ('requested', 'signed'))::bool as accepted;

-- name: UpsertImportedItem :one
insert into test_set_items (tenant_id, id, test_set_id, source_key, test_case_id, test_key, test_name, status, raw_status, last_run_at, position)
			values (app_tenant(), gen_random_uuid(), sqlc.arg(test_set_id)::uuid, sqlc.arg(source_key)::text, sqlc.narg(test_case_id)::uuid, sqlc.arg(test_key)::text, left(sqlc.arg(test_name)::text, 300), sqlc.arg(status)::text, left(sqlc.arg(raw_status)::text, 60), sqlc.narg(last_run_at)::pg_catalog.timestamptz, sqlc.arg(position)::int)
			on conflict (tenant_id, test_set_id, source_key) do update set status = excluded.status, raw_status = excluded.raw_status,
				last_run_at = excluded.last_run_at, test_case_id = coalesce(excluded.test_case_id, test_set_items.test_case_id), updated_at = now()
			returning id::text;

-- name: SetSetCycle :exec
update test_sets set cycle = left(sqlc.arg(cycle)::text, 200), release = case when cycle_kind is null then left(sqlc.arg(release)::text, 200) else release end where id = sqlc.arg(id)::uuid;

-- name: UpsertImportedRun :exec
insert into test_runs (tenant_id, id, origin, source_key, test_set_id, item_id, test_case_id, test_key, name, status, raw_status,
				executed_at, completed_at, duration_seconds, tester, tester_member_id, url, source_updated_at)
			values (app_tenant(), gen_random_uuid(), 'import', sqlc.arg(source_key)::text, sqlc.narg(test_set_id)::uuid, sqlc.narg(item_id)::uuid, sqlc.narg(test_case_id)::uuid, sqlc.arg(test_key)::text, left(sqlc.arg(name)::text, 300), sqlc.arg(status)::text, left(sqlc.arg(raw_status)::text, 60),
				sqlc.narg(at)::pg_catalog.timestamptz, sqlc.narg(at)::pg_catalog.timestamptz, sqlc.narg(duration)::int, sqlc.narg(tester)::text, sqlc.narg(member_id)::uuid, sqlc.arg(url)::text, now())
			on conflict (tenant_id, origin, source_key) do update set status = excluded.status, raw_status = excluded.raw_status, executed_at = excluded.executed_at,
				completed_at = excluded.completed_at, tester = excluded.tester, tester_member_id = excluded.tester_member_id, updated_at = now();

-- name: ImportedRunIDs :many
select substring(source_key from length(sqlc.arg(prefix)::text) + 6)::text from test_runs where origin = 'import' and source_key like sqlc.arg(prefix)::text || 'runs/%';

-- name: ImportedRunByKey :one
select id::text from test_runs where origin = 'import' and source_key = $1;

-- name: DeleteRunSteps :exec
delete from test_run_steps where run_id = $1;

-- name: InsertImportedRunStep :exec
insert into test_run_steps (tenant_id, run_id, position, action, expected, data, status, actual, executed_at)
						values (app_tenant(), sqlc.arg(run_id)::uuid, sqlc.arg(position)::int, sqlc.arg(action)::text, sqlc.arg(expected)::text, '', sqlc.arg(status)::text, sqlc.arg(actual)::text, sqlc.narg(at)::pg_catalog.timestamptz);

-- name: ImportedDefectElement :one
select element_id from test_defects where origin = 'import' and source_key = $1;

-- name: UpsertImportedDefect :exec
insert into test_defects (tenant_id, id, origin, source_key, external_id, project, summary, status, open, severity, raw_severity,
				test_set_ids, change_numbers, element_id, url, source_updated_at)
			values (app_tenant(), gen_random_uuid(), 'import', sqlc.arg(source_key)::text, sqlc.arg(external_id)::text, sqlc.arg(project)::text, left(sqlc.arg(summary)::text, 300), left(sqlc.arg(status)::text, 60), sqlc.arg(open)::bool, sqlc.arg(severity)::text, left(sqlc.arg(raw_severity)::text, 60), sqlc.arg(test_set_ids)::uuid[], sqlc.arg(change_numbers)::text[], sqlc.narg(element_id)::uuid, sqlc.arg(url)::text, now())
			on conflict (tenant_id, origin, source_key) do update set summary = excluded.summary, status = excluded.status,
				open = case when test_defects.element_id is null then excluded.open else test_defects.open end,
				severity = excluded.severity, raw_severity = excluded.raw_severity, test_set_ids = excluded.test_set_ids,
				change_numbers = excluded.change_numbers, element_id = coalesce(test_defects.element_id, excluded.element_id), updated_at = now();

-- name: LinkDefectToFailedCases :exec
insert into relations (tenant_id, type_id, source_id, target_id, created_by)
				select distinct app_tenant(), rt.id, r.test_case_id, sqlc.arg(bug_id)::uuid, sqlc.narg(member_id)::uuid from test_runs r, relation_types rt
				where rt.key = sqlc.arg(relation)::text and r.test_set_id = any(sqlc.arg(test_set_ids)::uuid[]) and r.test_case_id is not null and r.status = 'failed'
				on conflict do nothing;

-- name: SetCaseLinks :execrows
update ext_test_case set links = sqlc.arg(links)::jsonb where element_id = sqlc.arg(id)::uuid;

-- name: SetRunLinks :execrows
update test_runs set links = sqlc.arg(links)::jsonb where origin = 'import' and source_key = sqlc.arg(source_key)::text;

-- name: SavepointPhase :exec
savepoint fase;

-- name: RollbackToPhase :exec
rollback to savepoint fase;

-- name: ReleasePhase :exec
release savepoint fase;
