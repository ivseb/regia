-- name: ExceptionsOfRequirement :many
select x.element_id::text as id, e.ref::text as key, e.title, x.requirement_id::text as requirement_id, re.ref::text as requirement_key, re.title as requirement_title,
       coalesce(x.request_id::text, x.project_id::text, '')::text as request_id, x.impact_ids::text[] as impact_ids, x.reason, x.risk_level, x.risk_score, x.compensating, x.expires_on, x.stage,
       x.approval_request_id, x.requested_by, m.display_name as requested_by_name, x.approved_at, x.closed_at, x.notice_sent_at, x.created_at,
       coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as phase_cat, x.waiver_class_id, x.renewal_of, x.renewal_count
from ext_exception x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements re on (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = x.requirement_id
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by
where x.requirement_id = $1 order by x.created_at desc;

-- name: ExpiringExceptions :many
select x.element_id::text as id, e.ref::text as key, e.title, x.requirement_id::text as requirement_id, re.ref::text as requirement_key, re.title as requirement_title,
       coalesce(x.request_id::text, x.project_id::text, '')::text as request_id, x.impact_ids::text[] as impact_ids, x.reason, x.risk_level, x.risk_score, x.compensating, x.expires_on, x.stage,
       x.approval_request_id, x.requested_by, m.display_name as requested_by_name, x.approved_at, x.closed_at, x.notice_sent_at, x.created_at,
       coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as phase_cat, x.waiver_class_id, x.renewal_of, x.renewal_count
from ext_exception x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements re on (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = x.requirement_id
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by
where x.stage = 'approved' and (x.expires_on < sqlc.arg(today)::date or (x.notice_sent_at is null
  and x.expires_on <= sqlc.arg(today)::date + coalesce((select wc.notice_days from waiver_classes wc where wc.tenant_id = x.tenant_id and wc.id = x.waiver_class_id), sqlc.arg(notice_days)::int)))
order by x.expires_on for update of x skip locked;

