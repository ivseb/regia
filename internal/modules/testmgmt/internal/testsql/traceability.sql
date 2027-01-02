-- name: TraceTree :many
with recursive roots as (
			select sqlc.arg(project_id)::uuid as id union select element_id from ext_work_package where project_id = sqlc.arg(project_id)::uuid
			union select i.id from ext_work_package w
			join elements wp on wp.tenant_id=w.tenant_id and wp.id=w.element_id
			join elements i on i.tenant_id=w.tenant_id and i.id=w.impact_id
			join ext_impact x on x.tenant_id=w.tenant_id and x.element_id=i.id
			join project_requests r on r.tenant_id=w.tenant_id and r.request_id=x.request_id and r.project_id=w.project_id
			join elements d on d.tenant_id=r.tenant_id and d.id=r.request_id
			where sqlc.arg(linked)::bool and w.project_id=sqlc.arg(project_id)::uuid and wp.deleted_at is null and i.deleted_at is null and d.deleted_at is null
			  and (wp.confidential_root_id is null or conf_viewer_ok(wp.confidential_root_id))
			  and (i.confidential_root_id is null or conf_viewer_ok(i.confidential_root_id))
			  and (d.confidential_root_id is null or conf_viewer_ok(d.confidential_root_id))
			  and not (array[wp.space_id,i.space_id,d.space_id] && coalesce(sqlc.arg(hidden)::uuid[],'{}'))
		), tree as (
			select e.id, 1 as depth from elements e where e.parent_id in (select id from roots) and e.deleted_at is null
			union all
			select c.id, t.depth + 1 from elements c join tree t on c.parent_id = t.id where c.deleted_at is null and t.depth < 8
		)
		select e.id::text as id, coalesce(e.ref, '')::text as ref, e.title, et.key as type_key, et.name as type_name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as category, coalesce(e.parent_id::text, '')::text as parent_id
		from (select distinct id from tree) tree join elements e on e.tenant_id = app_tenant() and e.id = tree.id
		join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.number is not null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		  and not (sp.id = any(coalesce(sqlc.arg(hidden)::uuid[],'{}')))
		order by e.number,e.id limit 20001;

-- name: TraceRequirements :many
select e.id::text as id, coalesce(e.ref, '')::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as category, coalesce(src.ref,'')::text as source_ref, x.verification_method
		from ext_requirement x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		join elements src on src.tenant_id=x.tenant_id and src.id=coalesce(x.project_id,x.request_id)
		where (x.project_id = sqlc.arg(project_id)::uuid or (sqlc.arg(linked)::bool and x.project_id is null and x.request_id in
		  (select request_id from project_requests where project_id=sqlc.arg(project_id)::uuid)))
		  and e.number is not null and src.deleted_at is null
		  and (src.confidential_root_id is null or conf_viewer_ok(src.confidential_root_id))
		  and not (array[sp.id,src.space_id] && coalesce(sqlc.arg(hidden)::uuid[],'{}'))
		order by e.number,e.id limit sqlc.arg(row_limit)::int;

-- name: TraceCaseLinks :many
select r.target_id::text as target_id, c.id::text as case_id, coalesce(c.ref, '')::text as ref, c.title
			from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation)::text
			join elements c on c.tenant_id = r.tenant_id and c.id = r.source_id and c.deleted_at is null and c.number is not null
				and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id))
			join spaces sc on sc.tenant_id = c.tenant_id and sc.id = c.space_id
			left join options oc on oc.tenant_id = c.tenant_id and oc.id = c.state_id
			where r.target_id = any(sqlc.arg(targets)::uuid[]) and coalesce(oc.category, '') <> 'cancelled' order by c.number;

-- name: TraceOutcomes :many
with latest as (
       select i.test_case_id,s.cycle_kind,i.status,
        dense_rank() over(partition by i.test_case_id,s.cycle_kind
          order by max_activity desc,s.id desc) as pos
       from (
        select test_case_id,test_set_id,status,tenant_id,
         max(coalesce(last_run_at,updated_at)) over(partition by tenant_id,test_case_id,test_set_id) as max_activity
        from test_set_items where test_case_id=any(sqlc.arg(case_ids)::uuid[]) and status<>'na'
       ) i join test_sets s on s.tenant_id=i.tenant_id and s.id=i.test_set_id
       where s.origin in ('native','import') and s.cycle_kind is not null and (s.project_element_id=sqlc.arg(project_id)::uuid or s.project_element_id is null)
      )
      select test_case_id::text as test_case_id, cycle_kind::text as cycle_kind, (case
       when bool_or(status='failed') then 'failed'
       when bool_or(status='blocked') then 'blocked'
       when bool_or(status in ('no_run','not_completed')) then 'no_run'
       else 'passed' end)::text as outcome
      from latest where pos=1 group by test_case_id,cycle_kind order by test_case_id,cycle_kind;

-- name: TraceBugsOfCases :many
select r.source_id::text as case_id, b.id::text as bug_id, coalesce(b.ref, '')::text as ref, b.title
			from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation)::text
			join elements b on b.tenant_id = r.tenant_id and b.id = r.target_id and b.deleted_at is null and b.number is not null
				and (b.confidential_root_id is null or conf_viewer_ok(b.confidential_root_id))
			join element_types bt on bt.tenant_id = b.tenant_id and bt.id = b.type_id and bt.key = 'bug'
			join spaces sb on sb.tenant_id = b.tenant_id and sb.id = b.space_id
			left join options ob on ob.tenant_id = b.tenant_id and ob.id = b.state_id
			where r.source_id = any(sqlc.arg(case_ids)::uuid[]) and coalesce(ob.category, '') not in ('done', 'cancelled');
