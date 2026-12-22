-- name: WorkPackageProject :one
select project_id::text from ext_work_package where element_id = $1;

-- name: ManagesAnyProject :one
select exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
	join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	where ((t.key = sqlc.arg(project_type)::text and r.key = any(sqlc.arg(plans)::text[])) or (t.key = sqlc.arg(work_package_type)::text and r.key = any(sqlc.arg(part)::text[])))
	  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member)::uuid));

-- name: OwnRelationExists :one
select exists (select 1 from relations r
	join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(rel_key)::text
	where r.source_id = sqlc.arg(source_id) and r.target_id = sqlc.arg(target_id) and r.created_by = sqlc.narg(created_by)::uuid);

-- name: RiskLinkCounts :one
select
	(select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(mitigates_key)::text where r.target_id = sqlc.arg(element_id)) as controls,
	(select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(materializes_key)::text where r.target_id = sqlc.arg(element_id)) as incidents,
	coalesce((select bool_or(a.supports_critical_function) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(risk_of_key)::text
		join ext_application a on a.tenant_id = r.tenant_id and a.element_id = r.target_id where r.source_id = sqlc.arg(element_id)), false)::boolean as critical;

-- name: ElementRoleHolders :many
select coalesce(sh.member_id::text, '')::text as member_id, coalesce(sh.group_id::text, '')::text as group_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id where sh.element_id = sqlc.arg(element_id)::uuid and r.key = any(sqlc.arg(roles)::text[]);
