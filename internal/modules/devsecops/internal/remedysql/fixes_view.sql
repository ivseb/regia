-- name: ListFixes :many
select fa.id, fa.number, fa.service_id, sv.name as service_name, fa.application_element_id, ae.ref as application_ref, ae.title as application_title, a.criticality,
	fa.ref, fa.base_version, fa.version, fa.status, fa.engine, fa.url, fa.strategy, fa.verdict, fa.recheck, fa.fixed, fa.first_at, fa.updated_at,
	fa.released_at, fa.withdrawn_at, fa.approved_level, fa.approval_asked_at, fa.rejected,
	(select count(distinct d.member_id) from fix_attempt_decisions d where d.tenant_id = fa.tenant_id and d.attempt_id = fa.id
	   and d.decision = 'approved' and d.level = fa.verdict and fa.approval_asked_at is not null and d.at >= fa.approval_asked_at)::int as approvals
from fix_attempts fa
join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
left join elements ae on ae.tenant_id = fa.tenant_id and ae.id = fa.application_element_id
left join ext_application a on a.tenant_id = fa.tenant_id and a.element_id = fa.application_element_id
where (sqlc.arg(status_mode)::text = 'all'
	or (sqlc.arg(status_mode)::text = 'open' and fa.status in ('proposed','ready','merged'))
	or (sqlc.arg(status_mode)::text = 'pending' and (fa.status not in ('failed','abandoned','withdrawn') and not fa.rejected and fa.verdict <> 'green'
	and array_position(array['green','yellow','red'], fa.verdict) > array_position(array['green','yellow','red'], fa.approved_level)))
	or (sqlc.arg(status_mode)::text = 'status' and fa.status = sqlc.arg(status)::text))
  and not exists (select 1 from elements hx where hx.id in (fa.application_element_id, (select hs.application_element_id from services hs where hs.id = fa.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and (sqlc.arg(verdict)::text = '' or fa.verdict = sqlc.arg(verdict)::text)
  and (sqlc.arg(application)::text = '' or (fa.application_element_id::text = sqlc.arg(application)::text or ae.id = (select element_ref_id(sqlc.arg(application)::text))))
  and (sqlc.arg(service)::text = '' or (fa.service_id::text = sqlc.arg(service)::text or lower(sv.name) = lower(sqlc.arg(service)::text)))
  and (sqlc.arg(q_like)::text = '' or (lower(sv.name) like sqlc.arg(q_like)::text or lower(coalesce(ae.title, '')) like sqlc.arg(q_like)::text or lower(coalesce(ae.ref, '')) like sqlc.arg(q_like)::text or lower(fa.ref) like sqlc.arg(q_like)::text
       or exists (select 1 from unnest(fa.fixed) x where lower(x) like sqlc.arg(q_like)::text) or ('fx-' || fa.number) = lower(sqlc.arg(q_exact)::text)))
order by (fa.status not in ('failed','abandoned','withdrawn') and not fa.rejected and fa.verdict <> 'green'
	and array_position(array['green','yellow','red'], fa.verdict) > array_position(array['green','yellow','red'], fa.approved_level)) desc, array_position(array['green','yellow','red'], fa.verdict) desc, fa.updated_at desc, fa.id desc
limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;

-- name: CountFixes :one
select count(*)
from fix_attempts fa
join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
left join elements ae on ae.tenant_id = fa.tenant_id and ae.id = fa.application_element_id
left join ext_application a on a.tenant_id = fa.tenant_id and a.element_id = fa.application_element_id
where (sqlc.arg(status_mode)::text = 'all'
	or (sqlc.arg(status_mode)::text = 'open' and fa.status in ('proposed','ready','merged'))
	or (sqlc.arg(status_mode)::text = 'pending' and (fa.status not in ('failed','abandoned','withdrawn') and not fa.rejected and fa.verdict <> 'green'
	and array_position(array['green','yellow','red'], fa.verdict) > array_position(array['green','yellow','red'], fa.approved_level)))
	or (sqlc.arg(status_mode)::text = 'status' and fa.status = sqlc.arg(status)::text))
  and not exists (select 1 from elements hx where hx.id in (fa.application_element_id, (select hs.application_element_id from services hs where hs.id = fa.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and (sqlc.arg(verdict)::text = '' or fa.verdict = sqlc.arg(verdict)::text)
  and (sqlc.arg(application)::text = '' or (fa.application_element_id::text = sqlc.arg(application)::text or ae.id = (select element_ref_id(sqlc.arg(application)::text))))
  and (sqlc.arg(service)::text = '' or (fa.service_id::text = sqlc.arg(service)::text or lower(sv.name) = lower(sqlc.arg(service)::text)))
  and (sqlc.arg(q_like)::text = '' or (lower(sv.name) like sqlc.arg(q_like)::text or lower(coalesce(ae.title, '')) like sqlc.arg(q_like)::text or lower(coalesce(ae.ref, '')) like sqlc.arg(q_like)::text or lower(fa.ref) like sqlc.arg(q_like)::text
       or exists (select 1 from unnest(fa.fixed) x where lower(x) like sqlc.arg(q_like)::text) or ('fx-' || fa.number) = lower(sqlc.arg(q_exact)::text)));

-- name: FixByRef :one
select fa.id, fa.number, fa.service_id, sv.name as service_name, fa.application_element_id, ae.ref as application_ref, ae.title as application_title, a.criticality,
	fa.ref, fa.base_version, fa.version, fa.status, fa.engine, fa.url, fa.strategy, fa.verdict, fa.recheck, fa.fixed, fa.first_at, fa.updated_at,
	fa.released_at, fa.withdrawn_at, fa.approved_level, fa.approval_asked_at, fa.rejected,
	(select count(distinct d.member_id) from fix_attempt_decisions d where d.tenant_id = fa.tenant_id and d.attempt_id = fa.id
	   and d.decision = 'approved' and d.level = fa.verdict and fa.approval_asked_at is not null and d.at >= fa.approval_asked_at)::int as approvals
from fix_attempts fa
join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
left join elements ae on ae.tenant_id = fa.tenant_id and ae.id = fa.application_element_id
left join ext_application a on a.tenant_id = fa.tenant_id and a.element_id = fa.application_element_id
where (fa.id::text = sqlc.arg(ref)::text or ('FX-' || fa.number) = upper(sqlc.arg(ref)::text))
  and not exists (select 1 from elements hx where hx.id in (fa.application_element_id, (select hs.application_element_id from services hs where hs.id = fa.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id));

-- name: FixesOfFinding :many
select fa.id, fa.number, fa.service_id, sv.name as service_name, fa.application_element_id, ae.ref as application_ref, ae.title as application_title, a.criticality,
	fa.ref, fa.base_version, fa.version, fa.status, fa.engine, fa.url, fa.strategy, fa.verdict, fa.recheck, fa.fixed, fa.first_at, fa.updated_at,
	fa.released_at, fa.withdrawn_at, fa.approved_level, fa.approval_asked_at, fa.rejected,
	(select count(distinct d.member_id) from fix_attempt_decisions d where d.tenant_id = fa.tenant_id and d.attempt_id = fa.id
	   and d.decision = 'approved' and d.level = fa.verdict and fa.approval_asked_at is not null and d.at >= fa.approval_asked_at)::int as approvals
from fix_attempts fa
join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
left join elements ae on ae.tenant_id = fa.tenant_id and ae.id = fa.application_element_id
left join ext_application a on a.tenant_id = fa.tenant_id and a.element_id = fa.application_element_id
where fa.id in (select attempt_id from fix_attempt_findings where finding_id = sqlc.arg(finding_id))
  and not exists (select 1 from elements hx where hx.id in (fa.application_element_id, (select hs.application_element_id from services hs where hs.id = fa.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
order by fa.first_at desc limit 20;

-- name: FixesOfCVE :many
select fa.id, fa.number, fa.service_id, sv.name as service_name, fa.application_element_id, ae.ref as application_ref, ae.title as application_title, a.criticality,
	fa.ref, fa.base_version, fa.version, fa.status, fa.engine, fa.url, fa.strategy, fa.verdict, fa.recheck, fa.fixed, fa.first_at, fa.updated_at,
	fa.released_at, fa.withdrawn_at, fa.approved_level, fa.approval_asked_at, fa.rejected,
	(select count(distinct d.member_id) from fix_attempt_decisions d where d.tenant_id = fa.tenant_id and d.attempt_id = fa.id
	   and d.decision = 'approved' and d.level = fa.verdict and fa.approval_asked_at is not null and d.at >= fa.approval_asked_at)::int as approvals
from fix_attempts fa
join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
left join elements ae on ae.tenant_id = fa.tenant_id and ae.id = fa.application_element_id
left join ext_application a on a.tenant_id = fa.tenant_id and a.element_id = fa.application_element_id
where fa.id in (select ff.attempt_id from fix_attempt_findings ff
	join findings f on f.tenant_id = ff.tenant_id and f.id = ff.finding_id where f.cve = sqlc.arg(cve)::text)
  and not exists (select 1 from elements hx where hx.id in (fa.application_element_id, (select hs.application_element_id from services hs where hs.id = fa.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
order by fa.first_at desc limit 20;

-- name: FixDetailExtra :one
select fa.branch, fa.summary, fa.checks, fa.tests_before, fa.tests_after,
	case when true then fa.coverage_before::float8 end as coverage_before, case when true then fa.coverage_after::float8 end as coverage_after,
	fa.code_files, fa.code_lines, fa.remaining, fa.overrides, fa.reasons, wm.display_name as withdrawn_by_name, fa.withdraw_note
from fix_attempts fa left join members wm on wm.tenant_id = fa.tenant_id and wm.id = fa.withdrawn_by where fa.id = sqlc.arg(id);

-- name: FixChanges :many
select package, from_version, to_version, strategy, parent, layer from fix_attempt_changes where attempt_id = sqlc.arg(attempt_id) order by position;

-- name: FixDecisions :many
select m.display_name as member_name, d.decision, d.level, d.note, d.at from fix_attempt_decisions d
left join members m on m.tenant_id = d.tenant_id and m.id = d.member_id where d.attempt_id = sqlc.arg(attempt_id) order by d.at;
