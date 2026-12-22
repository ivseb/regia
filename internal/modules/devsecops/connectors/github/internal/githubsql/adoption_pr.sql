-- name: CountOpenAdoptions :one
select count(*) from pipeline_adoptions where integration_id = $1 and lower(repository) = lower(sqlc.arg(repository)::text) and state = 'open';

-- name: InsertAdoption :one
insert into pipeline_adoptions (tenant_id, application_element_id, integration_id, repository, base_branch, branch,
  pr_number, pr_url, title, state, policy_version, class_key, files, created_by, synced_at)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, 'open', $9, $10, $11, $12, now()) returning id;

-- name: AdoptionsByApplication :many
select id, application_element_id, integration_id, repository, base_branch, branch, pr_number, pr_url, title, state,
  policy_version, class_key, files, last_error, created_at, synced_at, closed_at from pipeline_adoptions
where application_element_id = $1 order by created_at desc limit 30;

-- name: AdoptionByID :many
select id, application_element_id, integration_id, repository, base_branch, branch, pr_number, pr_url, title, state,
  policy_version, class_key, files, last_error, created_at, synced_at, closed_at from pipeline_adoptions
where id = $1 order by created_at desc limit 30;

-- name: OpenAdoptionsToSync :many
select id, integration_id::text as integration_id, repository, pr_number from pipeline_adoptions
where state = 'open' and (sqlc.narg(application_id)::uuid is null or application_element_id = sqlc.narg(application_id)::uuid)
  and (sqlc.arg(force)::boolean or synced_at is null or synced_at < now() - interval '1 minute')
order by synced_at nulls first limit 100;

-- name: SetAdoptionError :exec
update pipeline_adoptions set last_error = $2, synced_at = now() where id = $1;

-- name: SetAdoptionState :exec
update pipeline_adoptions set state = $2, closed_at = $3, last_error = $4, synced_at = now(), updated_at = now() where id = $1;

-- name: AdoptionTenantsDue :many
select distinct tenant_id::text from pipeline_adoptions
where state = 'open' and (synced_at is null or synced_at < now() - interval '10 minutes') limit 50;

-- name: ApplyAdoptionEvent :execrows
update pipeline_adoptions set state = sqlc.arg(state)::text, closed_at = sqlc.narg(closed_at)::pg_catalog.timestamptz, synced_at = now(), updated_at = now(), last_error = null
where integration_id = $1 and lower(repository) = lower(sqlc.arg(repository)::text) and pr_number = sqlc.arg(pr_number)::int;

-- name: AdoptionsByApplications :many
select id, application_element_id, integration_id, repository, base_branch, branch, pr_number, pr_url, title, state,
  policy_version, class_key, files, last_error, created_at, synced_at, closed_at from pipeline_adoptions
where application_element_id = any(sqlc.arg(application_ids)::uuid[]) order by created_at desc limit 30;
