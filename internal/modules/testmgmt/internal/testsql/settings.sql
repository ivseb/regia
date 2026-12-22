-- name: GetTestingSettings :one
select t.source, sp.key as junit_space, t.updated_at from testing_settings t left join spaces sp on sp.tenant_id = t.tenant_id and sp.id = t.junit_space_id;

-- name: ListAppSources :many
select a.application_id::text as application_id, coalesce(e.ref, '') as ref, e.title, a.source, a.updated_at
		from testing_app_source a join elements e on e.tenant_id = a.tenant_id and e.id = a.application_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sa on sa.tenant_id = e.tenant_id and sa.id = e.space_id order by e.title;

-- name: SourceCounts :one
select (select count(*) from integrations where kind = 'alm') as integrations, (select count(*) from test_sets where origin = 'alm') as test_sets,
			(select count(*) from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))) as cases,
			(select count(*) from test_sets where origin <> 'alm') as cycles;

-- name: EnsureSettingsRow :exec
insert into testing_settings (tenant_id) values (app_tenant()) on conflict do nothing;

-- name: SetSettingsSource :exec
update testing_settings set source = $1;

-- name: SetSettingsJunitSpace :exec
update testing_settings set junit_space_id = sqlc.narg(space_id)::uuid;

-- name: ClearExitDefault :exec
update testing_settings set exit_defaults = exit_defaults - sqlc.arg(kind)::text;

-- name: SetExitDefault :exec
update testing_settings set exit_defaults = jsonb_set(exit_defaults, array[sqlc.arg(kind)::text], sqlc.arg(criteria)::jsonb);

-- name: TouchSettings :exec
update testing_settings set updated_by = sqlc.narg(member_id)::uuid, updated_at = now();

-- name: ClearAppSource :exec
delete from testing_app_source where application_id = $1;

-- name: SetAppSource :exec
insert into testing_app_source (tenant_id, application_id, source, updated_by) values (app_tenant(), $1, $2, sqlc.narg(member_id)::uuid)
			on conflict (tenant_id, application_id) do update set source = excluded.source, updated_by = excluded.updated_by, updated_at = now();
