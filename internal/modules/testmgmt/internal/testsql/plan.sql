-- name: CountSpaceCases :one
select count(*) from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		where e.space_id = $1 and t.key = $2 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.number is not null;

-- name: CountPlanCases :one
select count(*)
 from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join ext_test_case x on x.tenant_id = e.tenant_id and x.element_id = e.id
		left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
		left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
		where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		and e.space_id = sqlc.arg(space_id)::uuid and t.key = sqlc.arg(case_type)::text and e.deleted_at is null and e.number is not null
		and (sqlc.arg(folder)::text = ''
			or (sqlc.arg(folder)::text = 'none' and x.folder_id is null)
			or (sqlc.arg(folder)::text <> 'none' and case when sqlc.arg(deep)::bool then x.folder_id in (with recursive down as (select id from test_folders where id::text = sqlc.arg(folder)::text
				union all select c.id from test_folders c join down on c.parent_id = down.id) select id from down)
				else x.folder_id::text = sqlc.arg(folder)::text end))
		and (sqlc.arg(q)::text = '' or e.title ilike '%' || sqlc.arg(q)::text || '%' or e.id = (select element_ref_id(sqlc.arg(q)::text)) or x.automation_key ilike '%' || sqlc.arg(q)::text || '%')
		and (sqlc.arg(kind)::text = '' or coalesce(x.kind, 'manual') = sqlc.arg(kind)::text)
		and case when sqlc.arg(state)::text <> '' then coalesce(o.category, '') = sqlc.arg(state)::text else coalesce(o.category, '') <> 'cancelled' end;

-- name: ListPlanCases :many
select e.id, e.ref, e.title, coalesce(o.name, '') as state, coalesce(o.category, '') as state_category,
			coalesce(x.kind, 'manual') as kind, x.folder_id, coalesce(jsonb_array_length(x.steps), 0)::int as steps, e.visibility_limited,
			a.id as app_id, a.ref as app_key, a.title as app_title,
			(select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id where rt.key = 'verifies' and r.source_id = e.id) as covers
 from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join ext_test_case x on x.tenant_id = e.tenant_id and x.element_id = e.id
		left join elements a on a.tenant_id = x.tenant_id and a.id = x.application_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
		left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
		where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		and e.space_id = sqlc.arg(space_id)::uuid and t.key = sqlc.arg(case_type)::text and e.deleted_at is null and e.number is not null
		and (sqlc.arg(folder)::text = ''
			or (sqlc.arg(folder)::text = 'none' and x.folder_id is null)
			or (sqlc.arg(folder)::text <> 'none' and case when sqlc.arg(deep)::bool then x.folder_id in (with recursive down as (select id from test_folders where id::text = sqlc.arg(folder)::text
				union all select c.id from test_folders c join down on c.parent_id = down.id) select id from down)
				else x.folder_id::text = sqlc.arg(folder)::text end))
		and (sqlc.arg(q)::text = '' or e.title ilike '%' || sqlc.arg(q)::text || '%' or e.id = (select element_ref_id(sqlc.arg(q)::text)) or x.automation_key ilike '%' || sqlc.arg(q)::text || '%')
		and (sqlc.arg(kind)::text = '' or coalesce(x.kind, 'manual') = sqlc.arg(kind)::text)
		and case when sqlc.arg(state)::text <> '' then coalesce(o.category, '') = sqlc.arg(state)::text else coalesce(o.category, '') <> 'cancelled' end
		order by e.number limit sqlc.arg(row_limit)::int offset sqlc.arg(row_offset)::bigint;

-- name: LastOutcomes :many
select distinct on (r.test_case_id) r.test_case_id::text as test_case_id, r.status, r.executed_at
		from test_runs r where r.test_case_id = any(sqlc.arg(ids)::uuid[]) and r.executed_at is not null
			and (r.origin <> 'native' or r.completed_at is not null)
		order by r.test_case_id, r.executed_at desc;

-- name: ListCoveredCases :many
select c.id, c.ref, c.title, coalesce(o.name, '') as state, coalesce(o.category, '') as state_category,
			coalesce(x.kind, 'manual') as kind, x.folder_id, coalesce(jsonb_array_length(x.steps), 0)::int as steps,
			case when t.id = sqlc.arg(element_id)::uuid then null else t.id end as via_id, t.ref as via_key, t.title as via_title
		from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation)::text
		join elements t on t.tenant_id = r.tenant_id and t.id = r.target_id and t.deleted_at is null and (t.confidential_root_id is null or conf_viewer_ok(t.confidential_root_id))
		join spaces st on st.tenant_id = t.tenant_id and st.id = t.space_id
		join elements c on c.tenant_id = r.tenant_id and c.id = r.source_id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id)) and c.number is not null
		join spaces sc on sc.tenant_id = c.tenant_id and sc.id = c.space_id
		left join options o on o.tenant_id = c.tenant_id and o.id = c.state_id
		left join ext_test_case x on x.tenant_id = c.tenant_id and x.element_id = c.id
		where (t.id = sqlc.arg(element_id)::uuid or t.parent_id = sqlc.arg(element_id)::uuid) and coalesce(o.category, '') <> 'cancelled'
		order by sc.key, c.number limit 500;
