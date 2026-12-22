-- name: UnconfirmedStatements :many
-- I «non ci riguarda» che aspettano una seconda persona, con i problemi ancora aperti che toglierebbero.
select st.id::text as id, st.number, st.cve, coalesce(st.package, '')::text as package, coalesce(st.justification, '')::text as justification, st.note, st.created_at,
  coalesce(st.created_by::text, '')::text as created_by, coalesce(m.display_name, '')::text as author, f.application_element_id::text as application_id,
  max(case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end)::int as worst, bool_or(f.kev)::boolean as kev
from vuln_statements st
join findings f on f.tenant_id = st.tenant_id and (st.cve = f.cve or st.cve = any(f.aliases)) and (st.package is null or lower(st.package) = lower(coalesce(f.package, '')))
  and (st.application_id is null or st.application_id = f.application_element_id) and f.stage in ('open', 'taken', 'in_progress')
  and second_person_needed(f.severity, f.kev, st.created_at)
left join members m on m.tenant_id = st.tenant_id and m.id = st.created_by
where st.status = 'not_affected' and st.revoked_at is null and st.confirmed_at is null and st.until >= sqlc.arg(today)::date and f.application_element_id = any(sqlc.arg(ids)::uuid[])
group by st.tenant_id, st.id, m.display_name, f.application_element_id
order by worst desc, st.created_at, st.id;

-- name: UnconfirmedFalsePositives :many
select r.id::text as id, r.note, r.requested_at, coalesce(r.requested_by::text, '')::text as requested_by, coalesce(m.display_name, '')::text as author,
  f.application_element_id::text as application_id, coalesce(f.cve, f.rule_ref, '')::text as problem, coalesce(f.package, '')::text as package, coalesce(f.summary, '')::text as summary,
  case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end::int as worst, f.kev
from false_positive_requests r
join findings f on f.tenant_id = r.tenant_id and f.id = r.finding_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.requested_by
where r.decided_at is null and f.stage in ('open', 'taken', 'in_progress', 'resolved') and f.application_element_id = any(sqlc.arg(ids)::uuid[])
order by worst desc, r.requested_at, r.id;
