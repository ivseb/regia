-- name: ListImports :many
select i.id::text as id, i.integration_id::text as integration_id, i.domain, i.project, sp.key as space_key, a.id as app_id, a.ref as app_key, a.title as app_title,
	i.options, i.status, i.phase, i.counts, i.error, coalesce(m.display_name, '')::text as created_by, i.created_at, i.started_at, i.finished_at
	from alm_imports i join spaces sp on sp.tenant_id = i.tenant_id and sp.id = i.space_id
	left join elements a on a.tenant_id = i.tenant_id and a.id = i.application_id
	left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
	left join members m on m.tenant_id = i.tenant_id and m.id = i.created_by
	where (sqlc.arg(id)::text = '' or i.id::text = sqlc.arg(id)::text)
	order by i.created_at desc limit 100;

-- name: ListAlmIntegrations :many
select id::text as id, name, config from integrations where kind = 'alm' order by name;

-- name: AlmIntegrationConfig :one
select config from integrations where kind = 'alm' and id::text = $1;

-- name: MatchMemberByLogin :one
select m.id::text as id, m.display_name from members m left join accounts a on a.id = m.account_id
				where lower(split_part(coalesce(a.email, ''), '@', 1)) = lower(sqlc.arg(login)::text) or lower(m.display_name) = lower(sqlc.arg(login)::text)
				   or lower(m.display_name) = lower(replace(replace(sqlc.arg(login)::text, '.', ' '), '_', ' ')) limit 1;

-- name: ImportedCounts :one
select (select count(*) from ext_test_case where source_key like sqlc.arg(prefix)::text || '%') as cases,
				(select count(*) from test_runs where origin = 'import' and source_key like sqlc.arg(prefix)::text || '%') as runs;

-- name: ImportBusy :one
select exists (select 1 from alm_imports where integration_id::text = sqlc.arg(integration)::text and lower(domain) = lower(sqlc.arg(domain)::text) and lower(project) = lower(sqlc.arg(project)::text)
		and status in ('queued', 'running'));

-- name: InsertImport :one
insert into alm_imports (tenant_id, integration_id, domain, project, space_id, application_id, options, created_by)
		values (app_tenant(), sqlc.arg(integration_id)::uuid, sqlc.arg(domain)::text, sqlc.arg(project)::text, sqlc.arg(space_id)::uuid, sqlc.narg(application_id)::uuid, sqlc.arg(options)::jsonb, sqlc.narg(created_by)::uuid) returning id::text;

-- name: ImportIsPending :one
select exists (select 1 from alm_imports where id = $1 and status in ('queued', 'running'));

-- name: ListPendingImports :many
select tenant_id::text as tenant_id, id::text as id, coalesce(created_by::text, '')::text as member from alm_imports where status in ('queued', 'running');

-- name: CancelImport :exec
update alm_imports set status = 'cancelled', finished_at = now() where id = $1;

-- name: RequeueImport :exec
update alm_imports set status = 'queued', phase = '', error = '', started_at = null, finished_at = null where id = $1;

-- name: RollbackBugs :execrows
update elements e set deleted_at = now() from test_defects d where d.element_id = e.id and d.origin = 'import' and d.source_key like sqlc.arg(prefix)::text || '%' and e.deleted_at is null;

-- name: RollbackDefects :execrows
delete from test_defects where origin = 'import' and source_key like sqlc.arg(prefix)::text || '%';

-- name: RollbackRuns :execrows
delete from test_runs where origin = 'import' and source_key like sqlc.arg(prefix)::text || '%';

-- name: ImportedItemUnchanged :one
select exists(select from test_set_items where test_set_id = sqlc.arg(test_set_id)::uuid and source_key = sqlc.arg(source_key)::text and status = sqlc.arg(status)::text);

-- name: ImportedSetsWithAcceptance :one
select count(*) from test_sets s where s.origin = 'import' and s.source_key like sqlc.arg(prefix)::text || '%'
  and exists(select from acceptance_records r where r.cycle_id = s.id);

-- name: RollbackSets :execrows
delete from test_sets where origin = 'import' and source_key like sqlc.arg(prefix)::text || '%';

-- name: RollbackCases :execrows
update elements e set deleted_at = now() from ext_test_case x where x.element_id = e.id and x.source_key like sqlc.arg(prefix)::text || '%' and e.deleted_at is null;

-- name: RollbackFolders :execrows
delete from test_folders where source_key like sqlc.arg(prefix)::text || '%';

-- name: ClearCaseSourceKeys :exec
update ext_test_case set source_key = '' where source_key like sqlc.arg(prefix)::text || '%';

-- name: MarkImportsRolledBack :exec
update alm_imports set status = 'rolled_back', finished_at = now()
		where integration_id::text = sqlc.arg(integration)::text and lower(domain) = lower(sqlc.arg(domain)::text) and lower(project) = lower(sqlc.arg(project)::text) and status not in ('queued', 'running');
