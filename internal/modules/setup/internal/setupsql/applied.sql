-- name: ProcessBaselineVersion :one
select case when true then (select max(v.number) from process_versions v join process_definitions d on d.id = v.process_id
where d.key = sqlc.arg(process_key) and v.status <> 'draft'
  and (v.created_at = (select min(x.created_at) from process_versions x where x.process_id = d.id)
    or v.created_at in (select a.applied_at from setup_applied_models a where a.kind = 'model'))) end as number;

-- name: AppliedModels :many
select a.key, a.applied_at, m.display_name from setup_applied_models a
left join members m on m.tenant_id = a.tenant_id and m.id = a.applied_by where a.kind = 'model' order by a.applied_at;

-- name: RestoredProcesses :many
select key, restored_at from setup_applied_models where kind = 'process' and restored_at is not null;

-- name: ProcessModels :many
select key, model from setup_applied_models where kind = 'process' and model not in ('restore', 'check');

-- name: StarterCatalogs :many
select f.key, f.name, f.starter::text as starter, (a.verified_at is null)::boolean as unverified, a.verified_at, vm.display_name as verified_by,
       case when a.model in ('check', 'restore') then '' else coalesce(a.model, '') end::text as model
from frameworks f
left join setup_applied_models a on a.kind = 'catalog' and a.key = f.key
left join members vm on vm.tenant_id = a.tenant_id and vm.id = a.verified_by
where f.owner_tenant_id = app_tenant() and f.starter is not null order by f.name;

-- name: AppliedBody :one
select a.key, coalesce((select g.name from governance_bodies g where g.name = any(sqlc.arg(names)::text[]) limit 1), a.key)::text as name, a.model
from setup_applied_models a where a.kind = 'body' and a.key = sqlc.arg(body_key) and a.model = sqlc.arg(model);

-- name: RecordProcessRestore :exec
insert into setup_applied_models (tenant_id, model, kind, key, applied_by, restored_by, restored_at)
values (app_tenant(), 'restore', 'process', sqlc.arg(process_key), sqlc.arg(member_id)::uuid, sqlc.arg(member_id)::uuid, now())
on conflict (tenant_id, kind, key) do update set restored_by = excluded.restored_by, restored_at = now();

-- name: StarterFrameworkExists :one
select exists (select 1 from frameworks where owner_tenant_id = app_tenant() and key = sqlc.arg(key) and starter is not null);

-- name: RecordCatalogVerified :exec
insert into setup_applied_models (tenant_id, model, kind, key, applied_by, unverified, verified_by, verified_at)
values (app_tenant(), 'check', 'catalog', sqlc.arg(catalog_key), sqlc.arg(member_id)::uuid, false, sqlc.arg(member_id)::uuid, now())
on conflict (tenant_id, kind, key) do update set unverified = false, verified_by = excluded.verified_by, verified_at = now();

-- name: AppliedModelKeysByDate :many
select key from setup_applied_models where kind = 'model' order by applied_at;

-- name: AppliedModelKeys :many
select key from setup_applied_models where kind = 'model';

-- name: BodyModels :many
select key, model from setup_applied_models where kind = 'body';

-- name: ModelApplied :one
select exists (select 1 from setup_applied_models where kind = 'model' and key = sqlc.arg(key));

-- name: RecordApplied :exec
insert into setup_applied_models (tenant_id, model, kind, key, applied_by, unverified)
values (app_tenant(), sqlc.arg(model), sqlc.arg(kind), sqlc.arg(key), sqlc.narg(applied_by), sqlc.arg(unverified))
on conflict (tenant_id, kind, key) do update set applied_by = excluded.applied_by, applied_at = now();
