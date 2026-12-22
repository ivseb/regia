-- name: InsertCycle :one
insert into test_sets (tenant_id, id, origin, source_key, name, status, created_by)
		values (app_tenant(), gen_random_uuid(), 'native', gen_random_uuid()::text, 'nuovo', 'open', sqlc.narg(created_by)::uuid) returning id;

-- name: SetCycleKeys :exec
update test_sets set source_key = id::text, url = '/test/cycles/' || id where id = $1;

-- name: CycleScope :one
select (acceptance_status in ('requested','signed') or exists(select from acceptance_targets where cycle_id=sqlc.arg(id)::uuid))::bool as locked, coalesce(application_element_id::text,'')::text as application, release, environment, change_number from test_sets where id=sqlc.arg(id)::uuid for update;

-- name: CycleScopeUnchanged :one
select (coalesce(application_element_id::text,'')=sqlc.arg(application)::text and release=sqlc.arg(release)::text and environment=sqlc.arg(environment)::text and change_number=sqlc.arg(change_number)::text)::bool from test_sets where id=sqlc.arg(id)::uuid;

-- name: SetCycleName :exec
update test_sets set name = $2, updated_at = now() where id = $1;

-- name: SetCycleRelease :exec
update test_sets set release = $2, updated_at = now() where id = $1;

-- name: SetCycleEnvironment :exec
update test_sets set environment = $2, updated_at = now() where id = $1;

-- name: SetCycleDescription :exec
update test_sets set description = $2, updated_at = now() where id = $1;

-- name: SetCycleChangeNumber :exec
update test_sets set change_number = $2, updated_at = now() where id = $1;

-- name: SetCycleApplication :exec
update test_sets set application_element_id = sqlc.narg(application_id)::uuid, updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: SetCycleStartsOn :exec
update test_sets set starts_on = sqlc.narg(day)::date, updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: SetCycleEndsOn :exec
update test_sets set ends_on = sqlc.narg(day)::date, updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: SetCycleStatus :exec
update test_sets set status = $2, updated_at = now() where id = $1;

-- name: SyncDefectChangeNumbers :exec
update test_defects d set change_numbers = coalesce((select array_agg(distinct s.change_number) from test_sets s
				where s.id = any(d.test_set_ids) and s.change_number <> ''), '{}'), updated_at = now()
			where sqlc.arg(cycle_id)::uuid = any(d.test_set_ids) and d.origin = 'native';

-- name: CycleDatesInverted :one
select (starts_on is not null and ends_on is not null and ends_on < starts_on)::bool from test_sets where id = $1;

-- name: FolderCaseIDs :many
select e.id::text from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
			left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') <> 'cancelled' and x.folder_id in (
				with recursive down as (select id from test_folders where id::text = sqlc.arg(folder)::text
					union all select c.id from test_folders c join down on c.parent_id = down.id where sqlc.arg(deep)::bool)
				select id from down) order by e.number;

-- name: MemberExists :one
select exists (select 1 from members where id::text = $1);

-- name: LockCycleRow :exec
select 1 from test_sets where id=$1 for update;

-- name: PlanCycleItems :execrows
insert into test_set_items
      (tenant_id, id, test_set_id, source_key, test_case_id, test_key, test_name, status, assignee_id, position, variant)
      select app_tenant(), gen_random_uuid(), sqlc.arg(cycle_id)::uuid, e.id::text || case when u.variant='' then '' else ':'||u.variant end,
        e.id, e.ref, left(e.title,300), 'no_run', sqlc.narg(assignee_id)::uuid,
        (select coalesce(max(position),0) from test_set_items where test_set_id=sqlc.arg(cycle_id)::uuid) + u.ord, u.variant
      from unnest(sqlc.arg(cases)::uuid[], sqlc.arg(variants)::text[]) with ordinality as u(id,variant,ord)
      join elements e on e.id=u.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
      left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
      where coalesce(o.category,'')<>'cancelled'
      on conflict do nothing;

-- name: CountCycleItems :one
select count(*) from test_set_items where test_set_id=$1;

-- name: ItemCycleInfo :one
select s.id::text as id, s.origin, s.status from test_set_items i join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id
		where i.id::text = $1;

-- name: AssignItem :exec
update test_set_items set assignee_id = sqlc.narg(assignee_id)::uuid, updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: ItemHasRuns :one
select exists (select 1 from test_runs where item_id = sqlc.arg(item_id)::uuid);

-- name: DeleteItem :exec
delete from test_set_items where id = $1;

-- name: CycleKindScope :one
select cycle_kind, (acceptance_status in ('requested','signed') or exists(select from acceptance_targets where cycle_id=sqlc.arg(id)::uuid))::bool as locked, project_element_id from test_sets where id = sqlc.arg(id)::uuid;

-- name: SetCycleKind :exec
update test_sets set cycle_kind = sqlc.narg(kind)::text, updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: SetCycleProject :exec
update test_sets set project_element_id = sqlc.narg(project_id)::uuid, updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: SetCycleExitCriteria :exec
update test_sets set exit_criteria = sqlc.narg(criteria)::jsonb, updated_at = now() where id = sqlc.arg(id)::uuid;
