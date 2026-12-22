-- name: ListImportCreatedRoots :many
select distinct target_id::text as target_id from import_created where kind in ('field', 'space');

-- name: ListMembersForPlan :many
select id::text as id, display_name, coalesce(lower(email), '')::text as email, status from members;

-- name: IsServiceMember :one
select (member_type = 'service' and account_id is null)::bool as service from members where id = sqlc.arg(id)::uuid;

-- name: ListFieldsForPlan :many
select f.id::text as id, f.key, f.name, f.data_type, f.is_multi, f.option_set_id, f.archived,
  coalesce((f.settings->>'hours_per_day')::float8, 8)::float8 as hours_per_day,
  coalesce((select array_agg(t.key) from type_fields tf join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id
            where tf.field_id = f.id and tf.space_id is null), '{}')::text[] as types
from field_defs f;

-- name: ListFieldOptionsForPlan :many
select f.key, o.id::text as id, o.name from options o join field_defs f on f.tenant_id = o.tenant_id and f.option_set_id = o.option_set_id
where not o.archived;

-- name: ListRelationTypeIDs :many
select key, id::text as id from relation_types;

-- name: GetSpaceByKey :one
select id::text as id, name from spaces where key = sqlc.arg(key)::text;

-- name: CountWorkTypesInSpace :one
select count(*) from space_types st join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
where st.space_id = sqlc.arg(space_id)::uuid and t.key = any(sqlc.arg(keys)::text[]);

-- name: TeamNameUsed :one
select exists (select 1 from org_units where kind = 'team' and lower(name) = lower(sqlc.arg(name)::text));

-- name: GetTenantTimezone :one
select coalesce((select default_timezone from tenants where id = app_tenant()), 'Europe/Rome')::text as timezone;

-- name: GetTeamSpaceByKey :one
select s.id::text as id from spaces s join org_units t on t.tenant_id = s.tenant_id and t.space_id = s.id where s.key = sqlc.arg(key)::text;

-- name: SpaceKeyUsed :one
select exists (select 1 from spaces where key = sqlc.arg(key)::text);

-- name: ListMappableMembers :many
select id::text as id, display_name, coalesce(lower(email), '')::text as email from members
where status in ('active', 'invited') and member_type <> 'service';

-- name: ListActiveFieldDefs :many
select key, name, data_type, is_multi, aliases from field_defs where not archived;

-- name: ListFieldOptionNames :many
select o.name from options o join field_defs f on f.tenant_id = o.tenant_id and f.option_set_id = o.option_set_id
where f.key = sqlc.arg(key)::text and not o.archived;

-- name: ListCatalogSpaces :many
select s.key, s.name, t.name as team from spaces s join org_units t on t.tenant_id = s.tenant_id and t.space_id = s.id
where not s.archived order by s.key;

-- name: ListCatalogMembers :many
select id::text as id, display_name as name, coalesce(email, '')::text as email, status from members
where status in ('active', 'invited') and member_type <> 'service' order by lower(display_name);

-- name: ListCatalogFields :many
select f.key, f.name, f.data_type, f.is_multi as multi,
  coalesce((select array_agg(o.name order by o.ordinal) from options o where o.option_set_id = f.option_set_id and not o.archived), '{}')::text[] as options
from field_defs f where not f.archived and f.data_type not in ('money', 'group', 'element', 'version', 'state') order by lower(f.name);

-- name: ListCatalogRelations :many
select key, outward_name as name from relation_types where key <> all(sqlc.arg(excluded)::text[]) order by key;
