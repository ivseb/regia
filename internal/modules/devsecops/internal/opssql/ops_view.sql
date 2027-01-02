-- name: OpsRequestByRef :one
select r.id, r.number, r.kind, r.action_id, oa.name as action, r.service_id, sv.name as service, r.application_element_id, ae.ref as application_key, ae.title as application,
  r.finding_id, r.cve, r.package, r.environment, r.status, r.reason, r.detail, r.engine, r.sha, r.run_id, r.run_url, r.expected_ref,
  r.fix_attempt_id, case when fa.id is null then null else 'FX-' || fa.number end as fix_code, m.display_name as requested_by, r.via, r.created_at, r.updated_at, r.finished_at
from ops_requests r
join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
left join ops_actions oa on oa.tenant_id = r.tenant_id and oa.id = r.action_id
left join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.application_element_id
left join fix_attempts fa on fa.tenant_id = r.tenant_id and fa.id = r.fix_attempt_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.requested_by
where r.id::text = sqlc.arg(ref)::text or ('OP-' || r.number) = upper(sqlc.arg(ref)::text);

-- name: OpsRequestCounts :one
-- I conteggi per stato valgono con gli altri filtri, ma senza quello sullo stato.
select count(*) as total, count(*) filter (where r.status in ('checking','running')) as active, count(*) filter (where r.status = 'succeeded') as succeeded,
  count(*) filter (where r.status = 'failed') as failed, count(*) filter (where r.status in ('rejected','blocked')) as stopped
from ops_requests r
join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
left join ops_actions oa on oa.tenant_id = r.tenant_id and oa.id = r.action_id
left join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.application_element_id
left join fix_attempts fa on fa.tenant_id = r.tenant_id and fa.id = r.fix_attempt_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.requested_by
where (ae.id is null or ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
  and (not sqlc.arg(scoped)::bool or r.application_element_id = any(sqlc.arg(apps)::uuid[]))
  and (sqlc.arg(kind)::text = '' or r.kind = sqlc.arg(kind)::text)
  and (sqlc.arg(service)::text = '' or r.service_id::text = sqlc.arg(service)::text or lower(sv.name) = lower(sqlc.arg(service)::text))
  and (sqlc.arg(application)::text = '' or r.application_element_id::text = sqlc.arg(application)::text or r.application_element_id = (select element_ref_id(sqlc.arg(application)::text)))
  and (sqlc.arg(finding)::text = '' or r.finding_id::text = sqlc.arg(finding)::text)
  and (sqlc.arg(search)::text = '' or (lower(sv.name) like sqlc.arg(search_like)::text or lower(coalesce(ae.title, '')) like sqlc.arg(search_like)::text or lower(coalesce(ae.ref, '')) like sqlc.arg(search_like)::text
    or lower(r.cve) like sqlc.arg(search_like)::text or lower(r.package) like sqlc.arg(search_like)::text or ('op-' || r.number) = lower(sqlc.arg(search)::text)));

-- name: OpsRequestTotal :one
select count(*)
from ops_requests r
join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
left join ops_actions oa on oa.tenant_id = r.tenant_id and oa.id = r.action_id
left join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.application_element_id
left join fix_attempts fa on fa.tenant_id = r.tenant_id and fa.id = r.fix_attempt_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.requested_by
where (ae.id is null or ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
  and (not sqlc.arg(scoped)::bool or r.application_element_id = any(sqlc.arg(apps)::uuid[]))
  and (sqlc.arg(kind)::text = '' or r.kind = sqlc.arg(kind)::text)
  and (sqlc.arg(service)::text = '' or r.service_id::text = sqlc.arg(service)::text or lower(sv.name) = lower(sqlc.arg(service)::text))
  and (sqlc.arg(application)::text = '' or r.application_element_id::text = sqlc.arg(application)::text or r.application_element_id = (select element_ref_id(sqlc.arg(application)::text)))
  and (sqlc.arg(finding)::text = '' or r.finding_id::text = sqlc.arg(finding)::text)
  and (sqlc.arg(search)::text = '' or (lower(sv.name) like sqlc.arg(search_like)::text or lower(coalesce(ae.title, '')) like sqlc.arg(search_like)::text or lower(coalesce(ae.ref, '')) like sqlc.arg(search_like)::text
    or lower(r.cve) like sqlc.arg(search_like)::text or lower(r.package) like sqlc.arg(search_like)::text or ('op-' || r.number) = lower(sqlc.arg(search)::text)))
  and (sqlc.arg(status_group)::text = '' or case sqlc.arg(status_group)::text
    when 'active' then r.status in ('checking','running')
    when 'succeeded' then r.status = 'succeeded'
    when 'failed' then r.status = 'failed'
    when 'stopped' then r.status in ('rejected','blocked')
    else true end);

-- name: OpsRequestPage :many
select r.id, r.number, r.kind, r.action_id, oa.name as action, r.service_id, sv.name as service, r.application_element_id, ae.ref as application_key, ae.title as application,
  r.finding_id, r.cve, r.package, r.environment, r.status, r.reason, r.detail, r.engine, r.sha, r.run_id, r.run_url, r.expected_ref,
  r.fix_attempt_id, case when fa.id is null then null else 'FX-' || fa.number end as fix_code, m.display_name as requested_by, r.via, r.created_at, r.updated_at, r.finished_at
from ops_requests r
join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
left join ops_actions oa on oa.tenant_id = r.tenant_id and oa.id = r.action_id
left join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.application_element_id
left join fix_attempts fa on fa.tenant_id = r.tenant_id and fa.id = r.fix_attempt_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.requested_by
where (ae.id is null or ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
  and (not sqlc.arg(scoped)::bool or r.application_element_id = any(sqlc.arg(apps)::uuid[]))
  and (sqlc.arg(kind)::text = '' or r.kind = sqlc.arg(kind)::text)
  and (sqlc.arg(service)::text = '' or r.service_id::text = sqlc.arg(service)::text or lower(sv.name) = lower(sqlc.arg(service)::text))
  and (sqlc.arg(application)::text = '' or r.application_element_id::text = sqlc.arg(application)::text or r.application_element_id = (select element_ref_id(sqlc.arg(application)::text)))
  and (sqlc.arg(finding)::text = '' or r.finding_id::text = sqlc.arg(finding)::text)
  and (sqlc.arg(search)::text = '' or (lower(sv.name) like sqlc.arg(search_like)::text or lower(coalesce(ae.title, '')) like sqlc.arg(search_like)::text or lower(coalesce(ae.ref, '')) like sqlc.arg(search_like)::text
    or lower(r.cve) like sqlc.arg(search_like)::text or lower(r.package) like sqlc.arg(search_like)::text or ('op-' || r.number) = lower(sqlc.arg(search)::text)))
  and (sqlc.arg(status_group)::text = '' or case sqlc.arg(status_group)::text
    when 'active' then r.status in ('checking','running')
    when 'succeeded' then r.status = 'succeeded'
    when 'failed' then r.status = 'failed'
    when 'stopped' then r.status in ('rejected','blocked')
    else true end)
order by r.created_at desc, r.number desc, r.id desc limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;
