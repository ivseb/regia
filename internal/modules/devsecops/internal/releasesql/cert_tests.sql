-- name: CertTestSets :many
select s.origin, s.project, s.name, s.folder, s.cycle, s.release, s.url, coalesce(e.title, '')::text as application, coalesce(e.id::text, '')::text as application_id, s.id::text as cycle_id, s.acceptance_status,
	count(i.id) as planned, count(i.id) filter (where i.status = 'passed') as passed, count(i.id) filter (where i.status = 'failed') as failed,
	count(i.id) filter (where i.status = 'blocked') as blocked, count(i.id) filter (where i.status = 'not_completed') as not_completed,
	count(i.id) filter (where i.status = 'no_run') as no_run, count(i.id) filter (where i.status = 'na') as na
from test_sets s
left join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
left join elements e on e.tenant_id = s.tenant_id and e.id = s.application_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where s.change_number = any(sqlc.arg(numbers)::text[]) and test_origin_counts(s.origin, s.application_element_id) and not test_set_superseded(s.origin, s.source_key)
group by s.tenant_id, s.id, e.title, e.id order by coalesce(e.title, s.project), s.release, s.cycle, s.name, s.id;

-- name: GateTestCounts :one
select count(distinct s.id) as sets,
	count(i.id) as planned, count(i.id) filter (where i.status = 'passed') as passed, count(i.id) filter (where i.status = 'failed') as failed,
	count(i.id) filter (where i.status = 'blocked') as blocked, count(i.id) filter (where i.status = 'not_completed') as not_completed,
	count(i.id) filter (where i.status = 'no_run') as no_run, count(i.id) filter (where i.status = 'na') as na
from test_sets s left join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
where s.change_number = any(sqlc.arg(numbers)::text[]) and (s.application_element_id is null or s.application_element_id::text = sqlc.arg(application_id)::text)
	and test_origin_counts(s.origin, s.application_element_id) and not test_set_superseded(s.origin, s.source_key);

-- name: CertDefectCounts :many
select coalesce(nullif(severity, ''), 'unknown')::text as severity, count(*) as open from test_defects
where open and change_numbers && sqlc.arg(numbers)::text[] and test_defect_counts(origin, test_set_ids) and not test_defect_superseded(origin, source_key) group by 1;

-- name: CertDefectItems :many
select external_id, summary, severity, raw_severity, status, project, url from test_defects
where open and change_numbers && sqlc.arg(numbers)::text[] and test_defect_counts(origin, test_set_ids) and not test_defect_superseded(origin, source_key)
order by case severity when 'critical' then 0 when 'high' then 1 when 'medium' then 2 when 'low' then 3 else 4 end, project, external_id limit 50;

-- name: GateOpenDefects :one
select count(*) from test_defects where open and change_numbers && sqlc.arg(numbers)::text[] and severity = any(sqlc.arg(severities)::text[])
	and test_defect_counts(origin, test_set_ids) and not test_defect_superseded(origin, source_key);
