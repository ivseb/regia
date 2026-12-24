-- name: ConfigTeams :many
select id::text as id, name from org_units where kind = 'team' and not archived order by name;

-- name: ConfigGroups :many
select id::text as id, name from groups order by name;

-- name: ConfigMembers :many
select id::text as id, display_name as name from members where status = 'active' order by display_name, id;

-- name: ConfigRoles :many
select key::text as id, name from roles where 'object' = any(scopes) order by name;

-- name: ConfigBodies :many
select distinct on (kind) kind as id, name from governance_bodies where not archived order by kind, name;

-- name: ConfigFields :many
select key as id, name from field_defs where data_type in ('boolean', 'string', 'enum', 'text') order by name;

-- name: RiskChoices :many
select e.id::text as id, e.ref::text as key, e.title as name from elements e
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'risk'
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.number is not null
  and (sqlc.arg(q)::text = '' or lower(e.title) like '%' || lower(sqlc.arg(q)::text) || '%' or e.id = (select element_ref_id(sqlc.arg(q)::text)))
order by e.number desc limit 100;
