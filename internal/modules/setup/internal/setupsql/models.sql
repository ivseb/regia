-- name: FirstBodyNamed :one
select name from governance_bodies where name = any(sqlc.arg(names)::text[]) limit 1;

-- name: FirstBodyOfKind :one
select name from governance_bodies where kind = sqlc.arg(kind) and not archived order by lower(name) limit 1;

-- name: TypeNames :many
select key, name from element_types;

-- name: ProcessNames :many
select key, name from process_definitions;

-- name: BodyNames :many
select name, name as label from governance_bodies;

-- name: BodyNamesByKind :many
select kind, name from governance_bodies where not archived order by lower(name) desc;

-- name: FrameworkNames :many
select key, name from frameworks where owner_tenant_id = app_tenant();

-- name: FrameworkExists :one
select exists (select 1 from frameworks where owner_tenant_id = app_tenant() and key = sqlc.arg(key));

-- name: RenameProjectComplianceReview :exec
update review_types set name = 'Parere di conformità del progetto'
where key = 'project_compliance_opinion' and name = 'Parere compliance e DORA del progetto';

-- name: InsertBody :exec
insert into governance_bodies (tenant_id, id, name, kind, chair_id) values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(name), sqlc.arg(kind), sqlc.arg(chair_id)::uuid);

-- name: AddBodyMember :exec
insert into governance_body_members (tenant_id, body_id, member_id) values (app_tenant(), sqlc.arg(body_id)::uuid, sqlc.arg(member_id)::uuid);

-- name: MakeBodyBookable :exec
update governance_bodies set bookable = true where id = sqlc.arg(id)::uuid;

-- name: EnableModule :exec
insert into tenant_modules (tenant_id, module, enabled, updated_by) values (app_tenant(), sqlc.arg(module), true, sqlc.arg(member_id)::uuid)
on conflict (tenant_id, module) do update set enabled = true, updated_by = excluded.updated_by, updated_at = now();

-- name: ReviewTypeName :one
select name from review_types where key = sqlc.arg(key);

-- name: ProcessName :one
select name from process_definitions where key = sqlc.arg(key);

-- name: SetModuleEnabled :exec
insert into tenant_modules (tenant_id, module, enabled, updated_by) values (app_tenant(), sqlc.arg(module), sqlc.arg(enabled)::boolean, sqlc.arg(member_id)::uuid)
on conflict (tenant_id, module) do update set enabled = excluded.enabled, updated_by = excluded.updated_by, updated_at = now();
