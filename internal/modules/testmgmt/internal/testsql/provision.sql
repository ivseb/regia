-- name: CaseTypeID :one
select id from element_types where key = $1;

-- name: InsertCaseType :exec
insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), $1, $2, $3, 'devsecops', 'test_case', true);

-- name: AddCaseTypeToStorySpaces :exec
insert into space_types (tenant_id, space_id, type_id)
		select app_tenant(), st.space_id, sqlc.arg(type_id)::uuid from space_types st join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
		where t.key = 'story' on conflict do nothing;

-- name: InsertVerifiesRelation :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system, impact_direction, source_type_ids)
		values (app_tenant(), $1, $2, $3, $4, true, 'none', array[sqlc.arg(type_id)::uuid])
		on conflict do nothing;

-- name: InsertTestRole :exec
insert into roles (tenant_id, id, key, name, permissions) values (app_tenant(), $1, $2, $3, $4)
			on conflict (tenant_id, key) where key is not null do nothing;

-- name: HasProcessForType :one
select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
			where t.key = $1);
