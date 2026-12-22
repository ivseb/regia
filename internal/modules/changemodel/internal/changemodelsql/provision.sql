-- name: InsertSpace :exec
insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), $1, $2, $3, 'service', sqlc.narg(lead_id))
on conflict (tenant_id, key) do nothing;

-- name: TypeID :one
select id from element_types where key = $1;

-- name: InsertType :exec
insert into element_types (tenant_id, id, key, name, plural_name, module, extension, is_system)
values (app_tenant(), $1, $2, $3, 'Modelli di change standard', 'grc', 'change_model', true);

-- name: LinkSpaceType :exec
insert into space_types (tenant_id, space_id, type_id) select app_tenant(), s.id, sqlc.arg(type_id) from spaces s where s.key = sqlc.arg(space_key)
on conflict do nothing;

-- name: InsertCausedByRelation :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
values (app_tenant(), $1, $2, 'causato dal change', 'ha causato l''incidente', true) on conflict do nothing;

-- name: HasApprovalPolicy :one
select exists (select 1 from approval_policies where type_id = sqlc.arg(type_id) and lower(stage) = lower(sqlc.arg(stage)::text));

-- name: InsertApprovalPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules) values (app_tenant(), $1, $2, $3, $4, sqlc.arg(rules)::jsonb);

-- name: HasProcessDefinition :one
select exists (select 1 from process_definitions where type_id = $1);

-- name: HasProcessForType :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where t.key = $1);
