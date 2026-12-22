-- name: PolicyCurrent :one
select v.definition, p.current_version from pipeline_policy p
join pipeline_policy_versions v on v.tenant_id = p.tenant_id and v.version = p.current_version;

-- name: PolicyFieldOptions :many
select f.key, f.name from field_defs f
join type_fields tf on tf.tenant_id = f.tenant_id and tf.field_id = f.id
join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id and t.key = 'application'
where f.data_type in ('string', 'enum') group by f.key, f.name order by f.name;

-- name: PolicyObservedData :many
select distinct lower(btrim(k))::text from ext_application, unnest(string_to_array(data_classification, ',')) k
where btrim(k) <> '' order by 1 limit 50;

-- name: PolicyObservedExposure :many
select distinct lower(fields ->> sqlc.arg(field)::text)::text from elements where deleted_at is null and fields ->> sqlc.arg(field)::text is not null order by 1 limit 50;

-- name: PolicyObservedChecks :many
select distinct (c ->> 'name')::text from (select checks from check_runs order by at desc limit 500) r, jsonb_array_elements(r.checks) c
where c ->> 'name' is not null order by 1 limit 100;

-- name: PolicyFieldExists :one
select exists (select 1 from field_defs where key = sqlc.arg(key));

-- name: PolicyVersionAdd :exec
insert into pipeline_policy_versions (tenant_id, version, definition, note, created_by)
values (app_tenant(), sqlc.arg(version), sqlc.arg(definition), sqlc.arg(note), sqlc.narg(created_by));

-- name: PolicyCurrentSet :exec
insert into pipeline_policy (tenant_id, current_version) values (app_tenant(), sqlc.arg(current_version))
on conflict (tenant_id) do update set current_version = excluded.current_version, updated_at = now();

-- name: PolicyVersionGet :one
select v.version, v.note, v.created_at, m.display_name, v.definition from pipeline_policy_versions v
left join members m on m.tenant_id = v.tenant_id and m.id = v.created_by where v.version = sqlc.arg(version);
