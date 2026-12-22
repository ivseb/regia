-- name: FindApplicationByCode :one
select x.element_id::text from ext_application x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and upper(x.code) = upper(sqlc.arg(code)::text) limit 1;

-- name: MemberName :one
select display_name from members where id = $1;

-- name: GetCaseExt :one
select x.kind, x.folder_id, x.automation_key, x.preconditions, x.steps, x.steps_version, x.source_key, x.links,
			a.id as app_id, a.ref as app_key, a.title as app_title
		from ext_test_case x
		left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
		left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
		where x.element_id = sqlc.arg(id)::uuid;

-- name: InsertEmptyCaseExt :exec
insert into ext_test_case (tenant_id, element_id) values (app_tenant(), $1) on conflict do nothing;

-- name: FolderPath :one
with recursive up as (
			select id, parent_id, name, 1 as d from test_folders where id = sqlc.arg(id)::uuid
			union all select f.id, f.parent_id, f.name, up.d + 1 from test_folders f join up on f.id = up.parent_id where up.d < 50)
		select coalesce(string_agg(name, ' / ' order by d desc), '')::text from up;

-- name: ListVerifies :many
select e.id::text as id, e.ref, e.title, t.key, t.name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category
		from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
		join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.number is not null
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where rt.key = sqlc.arg(relation)::text and r.source_id = sqlc.arg(case_id)::uuid order by sp.key, e.number;

-- name: InsertCaseExt :exec
insert into ext_test_case (tenant_id, element_id, folder_id, application_id, kind, automation_key, preconditions, steps)
		values (app_tenant(), sqlc.arg(id)::uuid, sqlc.narg(folder_id)::uuid, sqlc.narg(application_id)::uuid, sqlc.arg(kind)::text, sqlc.arg(automation_key)::text, sqlc.arg(preconditions)::text, sqlc.arg(steps)::jsonb);

-- name: InsertCaseVersion :exec
insert into test_case_versions (tenant_id, case_id, version, preconditions, steps, created_by)
		values (app_tenant(), sqlc.arg(case_id)::uuid, sqlc.arg(version)::int, sqlc.arg(preconditions)::text, sqlc.arg(steps)::jsonb, sqlc.narg(created_by)::uuid) on conflict do nothing;

-- name: LockCaseExt :exec
select 1 from ext_test_case where element_id = $1 for update;

-- name: CaseStepsVersion :one
select steps_version from ext_test_case where element_id = $1;

-- name: SetCaseSteps :exec
update ext_test_case set preconditions = sqlc.arg(preconditions)::text, steps = sqlc.arg(steps)::jsonb, steps_version = sqlc.arg(version)::int where element_id = sqlc.arg(id)::uuid;

-- name: ElementSpaceID :one
select space_id::text from elements where id = $1;

-- name: SetCaseFolder :exec
update ext_test_case set folder_id = sqlc.narg(folder_id)::uuid where element_id = sqlc.arg(id)::uuid;

-- name: SetCaseKind :exec
update ext_test_case set kind = sqlc.arg(kind)::text where element_id = sqlc.arg(id)::uuid;

-- name: SetCaseApplication :exec
update ext_test_case set application_id = sqlc.narg(application_id)::uuid where element_id = sqlc.arg(id)::uuid;

-- name: SetCaseAutomationKey :exec
update ext_test_case set automation_key = sqlc.arg(automation_key)::text where element_id = sqlc.arg(id)::uuid;

-- name: ActiveMemberOrEmpty :one
select (sqlc.arg(member)::text = '' or exists (select 1 from members where id::text = sqlc.arg(member)::text and status = 'active'))::bool;

-- name: SetElementAssignee :exec
update elements set assignee_id = sqlc.narg(assignee_id)::uuid where id = sqlc.arg(id)::uuid;

-- name: TouchElement :exec
update elements set version = version + 1, updated_at = now(), updated_by = sqlc.narg(member_id)::uuid where id = sqlc.arg(id)::uuid;

-- name: ListCaseVersions :many
select v.version, v.preconditions, v.steps, coalesce(m.display_name, '')::text as created_by, v.created_at
		from test_case_versions v left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by
		where v.case_id = $1 order by v.version desc limit 200;

-- name: DeleteVerifiesRelation :exec
delete from relations r using relation_types rt
		where rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation)::text and r.source_id = sqlc.arg(source_id)::uuid and r.target_id = sqlc.arg(target_id)::uuid;
