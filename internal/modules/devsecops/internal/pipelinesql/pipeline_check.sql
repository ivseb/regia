-- name: PipelineNameConflict :one
select exists(select 1 from services where lower(name) = lower(sqlc.arg(name)::text)
  and (archived_at is not null or (coalesce(repository, '') <> '' and lower(repository) <> lower(sqlc.arg(repository)::text))
  or (sqlc.arg(application)::text <> '' and application_element_id is not null and application_element_id::text <> sqlc.arg(application)::text)));

-- name: PipelineCheckRecord :one
insert into pipeline_checks (tenant_id, service, repository, application, environment, version)
values (app_tenant(), sqlc.arg(service), sqlc.arg(repository), sqlc.arg(application), sqlc.arg(environment), sqlc.arg(version))
on conflict (tenant_id, service) do update
set checked_at = now(), repository = excluded.repository, application = excluded.application, environment = excluded.environment, version = excluded.version
returning checked_at;

-- name: PipelineChecksRecent :many
select application, environment, version, service, repository, checked_at from pipeline_checks order by checked_at desc, service limit 100;
