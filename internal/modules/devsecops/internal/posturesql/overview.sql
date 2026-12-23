-- name: Applications :many
-- Le applicazioni in uso che chi legge può vedere, con chi ne risponde. only_mine le restringe a quelle dei team di
-- cui la persona è referente o componente; led_only alle sole di cui è referente.
select e.id::text as id, e.ref, e.title, coalesce(a.criticality, '')::text as criticality, a.supports_critical_function, a.origin,
  -- Dati che farebbero gola a chi attacca. I valori scritti a mano prima della scelta guidata si leggono per parole.
  (lower(coalesce(a.data_classification, '')) ~ 'personal|anagraf|special|particolar|sanitar|salute|health|biometric|genetic|judicial|giudiziar|penal|criminal|financial|finanziar|pagament|payment|bancar|iban|credential|credenzial|password|segret|secret'
    and lower(coalesce(a.data_classification, '')) !~ '^(nessun|senza|non|no|none|not)[a-z]* ')::boolean as valuable,
  coalesce(a.lifecycle, '')::text as lifecycle, coalesce(t.id::text, '')::text as team_id, coalesce(t.name, '')::text as team,
  coalesce(m.id::text, '')::text as lead_id, coalesce(m.display_name, '')::text as lead,
  coalesce((select sp.name from app_suppliers(e.id) sp order by sp.valid_from desc limit 1), '')::text as supplier,
  exists (select 1 from installations i join services s on s.tenant_id = i.tenant_id and s.id = i.service_id
    where s.application_element_id = e.id and i.exposure = 'internet' and i.retired_at is null) as exposed
from ext_application a
join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id
where coalesce(a.lifecycle, '') <> 'retired' and a.joined_into is null
  and (sqlc.arg(application)::text = '' or e.ref = sqlc.arg(application)::text or e.id::text = sqlc.arg(application)::text)
  and (not sqlc.arg(only_mine)::boolean or t.manager_id = sqlc.narg(member_id)::uuid
    or (not sqlc.arg(led_only)::boolean and exists (select 1 from unit_members um where um.unit_id = t.id and um.member_id = sqlc.narg(member_id)::uuid
      and (um.valid_to is null or um.valid_to >= current_date))))
order by lower(e.title), e.id;

-- name: Units :many
select id::text as id, name, coalesce(parent_id::text, '')::text as parent_id, kind from org_units;

-- name: ExploitedProblems :many
-- Un problema per CVE e applicazione, anche se sta in più servizi. stage dice se la deroga lo copre già.
select f.application_element_id::text as application_id, coalesce(f.cve, f.rule_ref, '')::text as cve,
  coalesce(max(f.package), '')::text as package, coalesce(max(f.summary), '')::text as summary,
  coalesce(max(f.fixed_in), '')::text as fixed_in, min(f.first_seen)::timestamptz as first_seen, min(f.due_at)::timestamptz as due_at,
  array_agg(f.id::text order by f.id)::text[] as finding_ids,
  coalesce(array_agg(distinct s.name) filter (where s.name is not null), '{}')::text[] as services,
  coalesce(max(x.id::text), '')::text as pending_exception,
  bool_or(exists (select 1 from exploited_problems k where k.ransomware and k.cve = f.cve))::boolean as ransomware
from findings f
left join services s on s.tenant_id = f.tenant_id and s.id = f.service_id
left join vuln_exception_findings l on l.tenant_id = f.tenant_id and l.finding_id = f.id
  and exists (select 1 from vuln_exceptions p where p.tenant_id = l.tenant_id and p.id = l.exception_id and p.status = 'pending')
left join vuln_exceptions x on x.tenant_id = l.tenant_id and x.id = l.exception_id
where f.kev and f.stage in ('open', 'taken', 'in_progress') and f.application_element_id = any(sqlc.arg(ids)::uuid[])
group by f.application_element_id, coalesce(f.cve, f.rule_ref, '')
order by min(f.due_at) nulls last, 2;

-- name: ExploitedBefore :one
-- Quante delle applicazioni avevano un problema così in un momento passato, e si sapeva che era usato in attacchi.
select count(distinct f.application_element_id)::int from findings f
where f.kev and f.application_element_id = any(sqlc.arg(ids)::uuid[]) and f.first_seen <= sqlc.arg(at)::timestamptz
  and coalesce(f.kev_since, f.first_seen) <= sqlc.arg(at)::timestamptz
  and (f.closed_at is null or f.closed_at > sqlc.arg(at)::timestamptz) and f.stage not in ('false_positive', 'not_affected');

-- name: UnapprovedInstalls :many
-- Le versioni andate in produzione dove il gate ha delle regole, senza una risposta favorevole data prima. Vale la
-- stessa tolleranza di dieci minuti di RecordedReleaseDecision. Ciò che è uscito prima delle regole non conta.
with arrived as (
  select distinct on (d.application_element_id, d.service_id, d.environment_id, d.version)
    d.id, d.tenant_id, d.application_element_id, d.service_id, d.environment_id, d.version, d.started_at, e.name as environment
  from application_deployments_live d
  join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production and not e.ignored
  join gate_policies p on p.tenant_id = d.tenant_id and lower(p.environment) = lower(e.name) and p.mode <> 'off'
    and jsonb_array_length(p.rules) > 0 and d.started_at >= p.created_at
  where d.status = 'succeeded' and d.started_at >= sqlc.arg(since)::timestamptz and d.application_element_id = any(sqlc.arg(ids)::uuid[])
  order by d.application_element_id, d.service_id, d.environment_id, d.version, d.started_at
)
select a.id::text as id, a.application_element_id::text as application_id, coalesce(s.name, '')::text as service, a.version, a.environment, a.started_at,
  (g.id is not null)::boolean as asked, coalesce(g.reasons, '[]'::jsonb)::jsonb as reasons
from arrived a
left join services s on s.tenant_id = a.tenant_id and s.id = a.service_id
left join lateral (
  select d.id, d.outcome, d.reasons from gate_decisions d
  where d.tenant_id = a.tenant_id and d.application_element_id = a.application_element_id and lower(d.environment) = lower(a.environment)
    and lower(d.version) = lower(a.version) and (d.service_id is null or a.service_id is null or d.service_id = a.service_id)
    and d.created_at <= a.started_at + interval '10 minutes'
  order by d.created_at desc limit 1) g on true
where g.id is null or g.outcome = 'fail'
order by a.started_at desc, a.id;

-- name: Waivers :many
-- Le deroghe in attesa di una decisione, quelle in vigore che scadono entro la data, quelle in also e quelle su un
-- problema che dopo la decisione è risultato usato in attacchi (newly_exploited).
select x.id::text as id, x.number, x.application_id::text as application_id, x.reason, x.compensating, x.until, x.status, x.kind,
  x.requested_at, coalesce(x.requested_by::text, '')::text as requested_by_id, coalesce(m.display_name, '')::text as requested_by,
  x.renewal_count, wc.max_renewals, wc.max_days, wc.notice_days, coalesce(x.approval_request_id::text, '')::text as approval_request_id,
  coalesce((select array_agg(st.id::text order by st.ordinal, st.id) from approval_steps st where st.tenant_id = x.tenant_id and st.request_id = x.approval_request_id
    and st.decision = 'pending'), '{}')::text[] as step_ids,
  -- Chi deve rispondere dopo i passi che aspettano adesso.
  coalesce((select array_agg(distinct coalesce(am.display_name, gb.name, st.approver_role_key, '?')) from approval_steps st
    left join members am on am.tenant_id = st.tenant_id and am.id = st.approver_member_id
    left join governance_bodies gb on gb.tenant_id = st.tenant_id and gb.id = st.approver_body_id
    where st.tenant_id = x.tenant_id and st.request_id = x.approval_request_id and st.decision = 'pending'
      and st.ordinal > (select min(o.ordinal) from approval_steps o where o.tenant_id = st.tenant_id and o.request_id = st.request_id and o.decision = 'pending')), '{}')::text[] as next_steps,
  exists (select 1 from vuln_exceptions n where n.tenant_id = x.tenant_id and n.renewal_of = x.id and n.status = 'pending') as renewing,
  coalesce((select array_agg(distinct coalesce(f.cve, f.rule_ref, f.package, '')) from vuln_exception_findings l
    join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id where l.tenant_id = x.tenant_id and l.exception_id = x.id), '{}')::text[] as cves,
  coalesce((select array_agg(distinct f.package) filter (where f.package is not null) from vuln_exception_findings l
    join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id where l.tenant_id = x.tenant_id and l.exception_id = x.id), '{}')::text[] as packages,
  coalesce((select max(case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end) from vuln_exception_findings l
    join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id where l.tenant_id = x.tenant_id and l.exception_id = x.id), 1)::int as worst,
  coalesce((select bool_or(f.kev) from vuln_exception_findings l
    join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id where l.tenant_id = x.tenant_id and l.exception_id = x.id), false)::boolean as kev,
  late.exploited::boolean as newly_exploited
from vuln_exceptions x
cross join lateral (select x.status = 'approved' and exists (select 1 from vuln_exception_findings l
  join findings f on f.tenant_id = l.tenant_id and f.id = l.finding_id and f.kev and f.stage = 'exception' and f.kev_since > x.decided_at
  where l.tenant_id = x.tenant_id and l.exception_id = x.id) as exploited) late
left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by
left join waiver_classes wc on wc.tenant_id = x.tenant_id and wc.id = x.waiver_class_id
where x.application_id = any(sqlc.arg(ids)::uuid[]) and (x.status = 'pending' or (x.status = 'approved' and (x.until <= sqlc.arg(until)::date or x.id = any(sqlc.arg(also)::uuid[]) or late.exploited)))
order by x.until, x.number;

-- name: DecidedWaivers :many
select x.id::text as id, x.number, x.application_id::text as application_id, x.reason, x.until, x.status, x.decided_at::timestamptz as decided_at,
  coalesce((select string_agg(distinct m.display_name, ', ') from approval_steps st join members m on m.tenant_id = st.tenant_id and m.id = st.decided_by
    where st.tenant_id = x.tenant_id and st.request_id = x.approval_request_id), '')::text as decided_by,
  coalesce((select st.comment from approval_steps st where st.tenant_id = x.tenant_id and st.request_id = x.approval_request_id and st.comment is not null
    order by st.decided_at desc limit 1), '')::text as comment
from vuln_exceptions x
where x.application_id = any(sqlc.arg(ids)::uuid[]) and x.decided_at >= sqlc.arg(since)::timestamptz
  and x.status in ('approved', 'rejected', 'renewed', 'expired', 'revoked')
order by x.decided_at desc, x.number desc limit 200;

-- name: OnTimeByMonth :many
-- Dei problemi che andavano corretti in ogni mese, quanti lo sono stati entro la scadenza. Chi è coperto da una
-- deroga o non riguarda l'applicazione non conta.
select to_char(date_trunc('month', f.due_at at time zone 'Europe/Rome'), 'YYYY-MM')::text as month, f.application_element_id::text as application_id,
  count(*)::int as due, count(*) filter (where f.closed_at is not null and f.closed_at <= f.due_at)::int as on_time
from findings f
where f.application_element_id = any(sqlc.arg(ids)::uuid[]) and f.due_at >= sqlc.arg(since)::timestamptz and f.due_at <= sqlc.arg(now)::timestamptz
  and f.stage not in ('false_positive', 'not_affected', 'exception')
group by 1, 2 order by 1;

-- name: ProductionGateActive :one
select exists (select 1 from gate_policies p join environments e on e.tenant_id = p.tenant_id and lower(e.name) = lower(p.environment)
  where e.is_production and not e.ignored and p.mode <> 'off' and jsonb_array_length(p.rules) > 0);

-- name: ProblemsWithDeadline :many
-- Per ogni applicazione, i problemi ancora aperti che hanno una scadenza: quanti l'hanno passata e quanti ci arrivano.
select f.application_element_id::text as application_id,
  count(distinct coalesce(f.cve, f.rule_ref, f.id::text)) filter (where f.due_at < sqlc.arg(now)::timestamptz)::int as late,
  count(distinct coalesce(f.cve, f.rule_ref, f.id::text)) filter (where f.due_at >= sqlc.arg(now)::timestamptz)::int as soon,
  min(f.due_at)::timestamptz as due_at
from findings f
where f.stage in ('open', 'taken', 'in_progress') and f.due_at < sqlc.arg(until)::timestamptz and f.application_element_id = any(sqlc.arg(ids)::uuid[])
group by f.application_element_id
order by min(f.due_at), 1;
