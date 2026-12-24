-- name: ListCycles :many
select s.id::text as id, s.name, s.origin, s.status, a.id as app_id, a.ref as app_key, a.title as app_title, s.release, s.environment, s.change_number,
	s.starts_on, s.ends_on, s.cycle_kind, s.project_element_id as project_id, pj.ref as project_key, pj.title as project_title, s.acceptance_status, s.description,
	count(i.id)::int as planned, (count(i.id) filter (where i.status = 'passed'))::int as passed, (count(i.id) filter (where i.status = 'failed'))::int as failed,
	(count(i.id) filter (where i.status = 'blocked'))::int as blocked, (count(i.id) filter (where i.status = 'not_completed'))::int as not_completed,
	(count(i.id) filter (where i.status = 'no_run'))::int as no_run, (count(i.id) filter (where i.status = 'na'))::int as na,
	(count(i.id) filter (where i.assignee_id = sqlc.narg(member_id)::uuid and i.status in ('no_run', 'not_completed')))::int as mine
	from test_sets s
	left join elements pj on pj.tenant_id = s.tenant_id and pj.id = s.project_element_id and pj.deleted_at is null and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
	left join elements a on a.tenant_id = s.tenant_id and a.id = s.application_element_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
	left join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
	left join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
	where s.origin in ('native', 'import')
	and (sqlc.arg(cycle_id)::text = '' or s.id::text = sqlc.arg(cycle_id)::text)
	and (sqlc.arg(application)::text = '' or (a.id::text = sqlc.arg(application)::text or a.id = (select element_ref_id(sqlc.arg(application)::text))))
	and (sqlc.arg(status)::text not in ('open', 'closed')
		or (sqlc.arg(status)::text = 'open' and s.origin = 'native' and s.status = 'open')
		or (sqlc.arg(status)::text = 'closed' and (s.origin = 'import' or s.status = 'closed')))
	and (sqlc.arg(kind)::text = '' or (sqlc.arg(kind)::text = 'none' and s.cycle_kind is null) or (sqlc.arg(kind)::text <> 'none' and s.cycle_kind = sqlc.arg(kind)::text))
	and (sqlc.arg(project)::text = '' or (s.project_element_id::text = sqlc.arg(project)::text or s.project_element_id = (select element_ref_id(sqlc.arg(project)::text))))
	and (sqlc.arg(q)::text = '' or (s.name ilike '%' || sqlc.arg(q)::text || '%' or s.change_number = upper(sqlc.arg(q)::text) or s.release ilike '%' || sqlc.arg(q)::text || '%'))
	and (not sqlc.arg(mine)::bool or exists (select 1 from test_set_items m where m.test_set_id = s.id and m.assignee_id = sqlc.narg(member_id)::uuid))
	group by s.tenant_id, s.id, a.tenant_id, a.id, sa.tenant_id, sa.id, pj.tenant_id, pj.id
	order by (s.origin = 'native' and s.status = 'open') desc, coalesce(s.starts_on, s.first_seen_at::date) desc, s.name, s.id;

-- name: ListCycleItems :many
select i.id::text as id, i.test_case_id as case_id, coalesce(c.ref, i.test_key)::text as case_key, coalesce(c.title, i.test_name)::text as case_title,
			coalesce(x.kind, 'manual')::text as kind, coalesce(jsonb_array_length(x.steps), 0)::int as steps, i.status, i.assignee_id, coalesce(m.display_name, '')::text as assignee,
			i.last_run_at, coalesce(c.visibility_limited, false)::bool as limited,
			case when true then (select r.id from test_runs r where r.item_id = i.id and r.completed_at is null and r.origin = 'native' order by r.started_at desc limit 1) end as open_run_id,
			case when last_run.id is null then null else last_run.id end as last_run_id,
			(select count(*) from test_defects d where d.open and sqlc.arg(cycle_id)::uuid = any(d.test_set_ids) and d.element_id is not null
			   and exists (select 1 from test_run_steps rs join test_runs r on r.tenant_id = rs.tenant_id and r.id = rs.run_id where r.item_id = i.id and rs.bug_id = d.element_id)) as defects,
			x.folder_id, i.variant, coalesce(cs.name,'')::text as case_state, coalesce(x.steps_version,0)::int as revision, coalesce(last_run.case_version,0)::int as tested_revision
		from test_set_items i
		left join elements c on c.tenant_id = i.tenant_id and c.id = i.test_case_id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
		left join spaces sc on sc.tenant_id = c.tenant_id and sc.id = c.space_id
		left join ext_test_case x on x.tenant_id = c.tenant_id and x.element_id = c.id
		left join options cs on cs.tenant_id = c.tenant_id and cs.id = c.state_id
		left join lateral (
			select r.id, r.case_version from test_runs r
			where r.tenant_id = i.tenant_id and r.item_id = i.id and (r.completed_at is not null or r.origin <> 'native')
			order by r.executed_at desc nulls last, r.id desc limit 1
		) last_run on true
		left join members m on m.tenant_id = i.tenant_id and m.id = i.assignee_id
		where i.test_set_id = sqlc.arg(cycle_id)::uuid order by i.position, i.test_key limit 5000;

-- name: ListCycleDefects :many
select d.id::text as id, coalesce(e.ref, d.external_id)::text as key, d.summary, d.status, d.open, d.severity, d.url, e.ref as element_key
		from test_defects d
		left join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where sqlc.arg(cycle_id)::uuid = any(d.test_set_ids) order by d.open desc, case d.severity when 'critical' then 0 when 'high' then 1 when 'medium' then 2 when 'low' then 3 else 4 end, d.first_seen_at limit 200;

-- name: ChangeKnown :one
select exists (select 1 from changes where number = upper(sqlc.arg(number)::text) or upper(sqlc.arg(number)::text) = any(aliases));

-- name: Granters :many
select m.display_name from members m
		where m.status = 'active' and m.member_type = 'standard' and m.id is distinct from sqlc.narg(member_id)::uuid and exists (
		  select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
		  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
		    and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))
		order by m.display_name limit 3;
