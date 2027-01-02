-- name: ModuleReady :one
select exists (select 1 from element_types where key = $1);

-- name: WorkPackageScope :one
select project_id, application_id from ext_work_package where element_id = $1;

-- name: AcceptanceFactCounts :one
with planned as (
 select s.application_element_id,s.release,p.anchor_id,not acceptance_uncovered(p.anchor_id)
 and not exists(select from acceptance_gaps(p.anchor_id)) as ok
 from acceptance_plans p join test_sets s on s.id=p.anchor_id where s.project_element_id=sqlc.arg(project_id)::uuid and (sqlc.arg(app_id)::text='' or s.application_element_id::text=sqlc.arg(app_id)::text))
 select count(*)::bigint as total, (count(*) filter (where ok))::bigint as signed from (select ok from planned union all select acceptance_status='signed' from (
			select distinct on (coalesce(application_element_id::text, ''), lower(release)) acceptance_status
			from test_sets s where not exists(select from planned p where p.application_element_id=s.application_element_id and lower(p.release)=lower(s.release)) and origin in ('native', 'import') and cycle_kind = 'acceptance' and project_element_id = sqlc.arg(project_id)::uuid
			  and (sqlc.arg(app_id)::text = '' or application_element_id is null or application_element_id::text = sqlc.arg(app_id)::text)
			order by coalesce(application_element_id::text, ''), lower(release), first_seen_at desc) l) z;

-- name: OpenFailedItems :one
select count(*) from test_set_items i join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id
		where s.origin = 'native' and s.status = 'open' and s.project_element_id = sqlc.arg(project_id)::uuid and i.status = 'failed'
		  and (sqlc.arg(app_id)::text = '' or s.application_element_id is null or s.application_element_id::text = sqlc.arg(app_id)::text);

-- name: OpenCycleIDs :many
select id::text from test_sets where origin = 'native' and status = 'open' and project_element_id = sqlc.arg(project_id)::uuid
		and (sqlc.arg(app_id)::text = '' or application_element_id is null or application_element_id::text = sqlc.arg(app_id)::text) order by first_seen_at limit 50;
