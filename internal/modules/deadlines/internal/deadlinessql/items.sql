-- name: WaiverItems :many
select x.element_id::text as id, e.ref::text as key, re.ref::text as object_ref, re.title as object, x.expires_on, x.stage, x.renewal_count::int as renewals,
       coalesce(wc.name, '')::text as class, coalesce(wc.key, '')::text as class_key, wc.max_renewals,
       coalesce(wc.notice_days, (select expiry_notice_days from requirement_settings limit 1), 14)::int as notice_days,
       coalesce(bd.id, '')::text as body_id, coalesce(bd.name, '')::text as body, coalesce(bd.kind, '')::text as body_kind,
       exists (select 1 from ext_exception n where n.renewal_of = x.element_id and n.stage in ('draft','pending'))::boolean as renewing
from ext_exception x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join elements re on re.tenant_id = x.tenant_id and re.id = x.requirement_id and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
left join waiver_classes wc on wc.tenant_id = x.tenant_id and wc.id = x.waiver_class_id
left join lateral (select gb.id::text as id, gb.name, gb.kind from approval_steps st
	    join governance_bodies gb on gb.tenant_id = st.tenant_id and gb.id = st.approver_body_id
	    where st.request_id = x.approval_request_id order by st.ordinal limit 1) bd on true
where x.stage in ('approved', 'expired') and x.expires_on >= sqlc.arg(today)::date - sqlc.arg(lookback_days)::int;

-- name: OverrideItems :many
select o.id::text as id, e.ref::text as object_ref, e.title, o.environment, o.expires_at, coalesce(bd.id, '')::text as body_id, coalesce(bd.name, '')::text as body, coalesce(bd.kind, '')::text as body_kind
from gate_overrides o
join elements e on e.tenant_id = o.tenant_id and e.id = o.application_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join lateral (select gb.id::text as id, gb.name, gb.kind from approval_steps st
	    join governance_bodies gb on gb.tenant_id = st.tenant_id and gb.id = st.approver_body_id
	    where st.request_id = o.approval_request_id order by st.ordinal limit 1) bd on true
where o.status = 'approved' and o.expires_at is not null and o.expires_at >= sqlc.arg(today)::date;
