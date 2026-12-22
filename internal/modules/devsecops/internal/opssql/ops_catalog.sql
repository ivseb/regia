-- name: OpsSettings :one
select per_service_hour, per_tenant_hour, window_minutes from ops_settings;

-- name: UpsertOpsSettings :exec
insert into ops_settings (tenant_id, per_service_hour, per_tenant_hour, window_minutes, updated_by, updated_at)
values (app_tenant(), $1, $2, $3, sqlc.narg(updated_by), $4)
on conflict (tenant_id) do update set per_service_hour = excluded.per_service_hour,
  per_tenant_hour = excluded.per_tenant_hour, window_minutes = excluded.window_minutes, updated_by = excluded.updated_by, updated_at = excluded.updated_at;

-- name: IntegrationOfKindExists :one
select exists (select 1 from integrations where id::text = sqlc.arg(id)::text and kind = sqlc.arg(kind)::text);

-- name: InsertOpsAction :exec
insert into ops_actions (tenant_id, id, kind, name, engine, integration_id, workflow, ref, created_by, created_at, updated_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(kind), sqlc.arg(name), sqlc.arg(engine), sqlc.narg(integration_id), sqlc.arg(workflow), sqlc.arg(ref),
  sqlc.narg(created_by), sqlc.arg(at), sqlc.arg(at));

-- name: UpdateOpsAction :execrows
update ops_actions set kind = sqlc.arg(kind), name = sqlc.arg(name), engine = sqlc.arg(engine), integration_id = sqlc.narg(integration_id),
  workflow = sqlc.arg(workflow), ref = sqlc.arg(ref), updated_at = sqlc.arg(at)
where id::text = sqlc.arg(id)::text;

-- name: SetOpsActionRevision :exec
update ops_actions set revision = $2 where id = $1;

-- name: SetOpsActionEnabled :exec
update ops_actions set enabled = $2 where id = $1;

-- name: ClearOpsActionTrigger :exec
update ops_actions set trigger_secret_enc = null, trigger_set_at = null where id = $1;

-- name: SetOpsActionTrigger :exec
update ops_actions set trigger_secret_enc = $2, trigger_set_at = $3 where id = $1;

-- name: OpsActionID :one
select id from ops_actions where id::text = $1;

-- name: ApproveOpsSHA :exec
insert into ops_action_shas (tenant_id, action_id, sha, note, approved_by, approved_at)
values (app_tenant(), sqlc.arg(action_id), sqlc.arg(sha), sqlc.arg(note), sqlc.narg(approved_by), sqlc.arg(approved_at))
on conflict (tenant_id, action_id, sha) do update set note = excluded.note, approved_by = excluded.approved_by, approved_at = excluded.approved_at;

-- name: RevokeOpsSHA :execrows
delete from ops_action_shas where action_id::text = sqlc.arg(action_id)::text and sha = sqlc.arg(sha);

-- name: LoadOpsAction :one
-- La credenziale di avvio dell'integrazione è la GitHub App «azioni» (actions_installation_id nella configurazione del connettore).
select a.id, a.kind, a.name, a.engine, a.workflow, a.ref, a.integration_id, a.revision, a.enabled, a.trigger_secret_enc,
  coalesce((select array_agg(sha order by sha) from ops_action_shas s where s.tenant_id = a.tenant_id and s.action_id = a.id), '{}')::text[] as approved,
  coalesce(coalesce(i.config->>'actions_installation_id', '') <> '', false)::bool as app_trigger
from ops_actions a left join integrations i on i.tenant_id = a.tenant_id and i.id = a.integration_id where a.id::text = $1;

-- name: OpsActionFor :one
select id from ops_actions where kind = sqlc.arg(kind) and enabled
  and (sqlc.arg(provider)::text = '' or sqlc.arg(provider)::text = 'other' or engine = sqlc.arg(provider)::text or engine = 'simulated')
order by (engine = sqlc.arg(provider)::text) desc, created_at limit 1;

-- name: OpsServicesFor :many
select sv.id, sv.name, coalesce(sv.repository, '') as repository, coalesce(sv.provider, '') as provider, sv.application_element_id
from services sv where sv.archived_at is null and coalesce(sv.repository, '') <> ''
  and (sqlc.arg(engine_name)::text = 'simulated' or sv.provider is null or sv.provider = 'other' or sv.provider = sqlc.arg(engine_name)::text)
order by lower(sv.name) limit sqlc.arg(row_limit)::bigint;

-- name: UpsertOpsFileState :exec
insert into ops_file_states (tenant_id, action_id, service_id, sha, error, checked_at)
values (app_tenant(), sqlc.arg(action_id), sqlc.arg(service_id), sqlc.arg(sha), sqlc.arg(error), sqlc.arg(checked_at))
on conflict (tenant_id, action_id, service_id) do update set
  sha = case when excluded.error in ('', sqlc.arg(file_missing)::text) then excluded.sha else ops_file_states.sha end,
  error = excluded.error, checked_at = excluded.checked_at;

-- name: OpsFileStateSHA :one
select sha from ops_file_states where action_id = $1 and service_id = $2;

-- name: OpsActionHeader :one
select a.id, a.kind, a.name, a.engine, a.integration_id, i.name as integration, a.workflow, a.ref, a.revision, a.enabled,
  (a.trigger_secret_enc is not null)::bool as sealed, a.trigger_set_at, a.created_at, a.updated_at,
  coalesce(coalesce(i.config->>'actions_installation_id', '') <> '', false)::bool as via_app
from ops_actions a left join integrations i on i.tenant_id = a.tenant_id and i.id = a.integration_id where a.id::text = $1;

-- name: OpsActionSHAs :many
select s.sha, s.note, m.display_name as approved_by, s.approved_at from ops_action_shas s
left join members m on m.tenant_id = s.tenant_id and m.id = s.approved_by where s.action_id = $1 order by s.approved_at desc;

-- name: OpsActionFiles :many
select f.service_id, s.name as service, f.sha, f.error, f.checked_at,
  exists (select 1 from ops_action_shas a where a.tenant_id = f.tenant_id and a.action_id = f.action_id and a.sha = f.sha) as approved
from ops_file_states f join services s on s.tenant_id = f.tenant_id and s.id = f.service_id and s.archived_at is null where f.action_id = $1
order by (f.sha <> '' and not exists (select 1 from ops_action_shas a where a.tenant_id = f.tenant_id and a.action_id = f.action_id and a.sha = f.sha)) desc,
  lower(s.name), s.id;

-- name: OpsActionIDs :many
select id from ops_actions order by array_position(array['prepare_fix','rescan','renovate'], kind), lower(name);

-- name: OpsIntegrations :many
select id, name, kind from integrations where kind in ('github','gitlab','gitea') order by kind, lower(name);
