-- name: LedApplications :many
select a.element_id::text from ext_application a
join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id where t.manager_id = sqlc.arg(member_id)::uuid;

-- name: StatementApplicationByRef :one
select ae.id::text from elements ae join ext_application x on x.tenant_id = ae.tenant_id and x.element_id = ae.id
where (ae.id::text = sqlc.arg(ref)::text or ae.id = (select element_ref_id(sqlc.arg(ref)::text)))
  and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id));

-- name: NextStatementNumber :one
select coalesce(max(number), 0) + 1 from vuln_statements;

-- name: InsertStatement :exec
insert into vuln_statements (tenant_id, id, number, cve, package, application_id, status, justification, note, until, created_by, created_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(number), sqlc.arg(cve), sqlc.narg(package), sqlc.narg(application_id), sqlc.arg(status), sqlc.narg(justification),
  sqlc.arg(note), sqlc.arg(until), sqlc.narg(created_by), sqlc.arg(created_at));

-- name: StatementForRevoke :one
select application_id, revoked_at from vuln_statements where id::text = sqlc.arg(id)::text
  and (application_id is null or not exists (select 1 from elements hx where hx.id = application_id and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))) for update;

-- name: RevokeStatement :exec
update vuln_statements set revoked_at = sqlc.arg(revoked_at), revoked_by = sqlc.narg(revoked_by), revoke_note = sqlc.arg(revoke_note) where id::text = sqlc.arg(id)::text;

-- name: ReopenEndedStatementFindings :execrows
with old as (
  select f.id from findings f
  left join lateral vuln_best_statement(f.cve, f.aliases, f.package, f.application_element_id, sqlc.arg(today)::date) b on true
  where f.stage = 'not_affected' and (b.id is null or b.status <> 'not_affected'
    or (b.confirmed_at is null and second_person_needed(f.severity, f.kev, b.created_at)))
  for update of f),
upd as (update findings f set
    stage = case when f.status = 'fixed' then 'closed' else 'open' end,
    closed_at = case when f.status = 'fixed' then sqlc.arg(now)::pg_catalog.timestamptz else null end,
    closed_reason = case when f.status = 'fixed' then 'auto' else null end,
    statement_id = null, notice_level = 0
  from old where f.id = old.id returning f.id, f.stage)
insert into vuln_events (tenant_id, finding_id, at, kind, from_stage, to_stage, note)
select app_tenant(), id, sqlc.arg(now)::pg_catalog.timestamptz, 'vex_ended', 'not_affected', stage, 'La dichiarazione «non ci riguarda» non vale più (scaduta, ritirata o sostituita)' from upd;

-- name: CloseFindingsNotAffected :execrows
with old as (
  select f.id, f.stage, b.id as sid, b.number, b.justification, b.created_by from findings f
  join lateral vuln_best_statement(f.cve, f.aliases, f.package, f.application_element_id, sqlc.arg(today)::date) b on true
  where f.stage = any(sqlc.arg(open_stages)::text[]) and f.exception_id is null and b.status = 'not_affected'
    and (b.confirmed_at is not null or not second_person_needed(f.severity, f.kev, b.created_at))
  for update of f),
upd as (update findings f set stage = 'not_affected', statement_id = old.sid, closed_at = sqlc.arg(now)::pg_catalog.timestamptz, closed_reason = 'not_affected'
  from old where f.id = old.id returning f.id, old.stage as from_stage, old.number, old.justification, old.created_by)
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
select app_tenant(), u.id, sqlc.arg(now)::pg_catalog.timestamptz, u.created_by, 'vex', u.from_stage, 'not_affected',
       'VEX-' || u.number || ': non ci riguarda (' || coalesce(j.name, u.justification) || ')'
from upd u left join unnest(sqlc.arg(justification_codes)::text[], sqlc.arg(justification_names)::text[]) as j(code, name) on j.code = u.justification;

-- name: RememberOpenStatements :exec
update findings f set statement_id = b.sid
from (select f2.id, (select x.id from vuln_best_statement(f2.cve, f2.aliases, f2.package, f2.application_element_id, sqlc.arg(today)::date) x
        where x.status <> 'not_affected' or x.confirmed_at is not null or not second_person_needed(f2.severity, f2.kev, x.created_at)) as sid
      from findings f2 where f2.stage = any(sqlc.arg(open_stages)::text[])) b
where f.id = b.id and f.statement_id is distinct from b.sid;

-- name: FindingsNeedingSecondPerson :many
-- Fra i problemi indicati, quelli che per diventare falsi positivi aspettano una seconda persona.
select id::text from findings where id = any(sqlc.arg(ids)::uuid[]) and stage in ('open', 'taken', 'in_progress', 'resolved') and exception_id is null
  and second_person_needed(severity, kev, sqlc.arg(now)::pg_catalog.timestamptz) for update;

-- name: RequestFalsePositive :exec
insert into false_positive_requests (finding_id, note, requested_by, requested_at)
select unnest(sqlc.arg(ids)::uuid[]), sqlc.arg(note), sqlc.narg(member_id)::uuid, sqlc.arg(now)::pg_catalog.timestamptz
on conflict (tenant_id, finding_id) where decided_at is null do nothing;

-- name: FalsePositiveRequest :one
select r.finding_id::text as finding_id, r.note, coalesce(r.requested_by::text, '')::text as requested_by, (r.decided_at is not null)::boolean as decided,
  coalesce(f.application_element_id::text, '')::text as application_id
from false_positive_requests r join findings f on f.tenant_id = r.tenant_id and f.id = r.finding_id where r.id::text = sqlc.arg(id)::text for update of r;

-- name: DecideFalsePositive :exec
update false_positive_requests set decided_by = sqlc.narg(member_id)::uuid, decided_at = sqlc.arg(now)::pg_catalog.timestamptz, accepted = sqlc.arg(accepted)::boolean, decision_note = sqlc.arg(note)
where id::text = sqlc.arg(id)::text;

-- name: StatementForConfirm :one
select coalesce(application_id::text, '')::text as application_id, coalesce(created_by::text, '')::text as created_by, (revoked_at is not null or confirmed_at is not null)::boolean as decided
from vuln_statements where id::text = sqlc.arg(id)::text and status = 'not_affected' for update;

-- name: ConfirmStatement :exec
update vuln_statements set confirmed_by = sqlc.narg(member_id)::uuid, confirmed_at = sqlc.arg(now)::pg_catalog.timestamptz where id::text = sqlc.arg(id)::text;

-- name: SecurityPeople :many
-- Chi fa sicurezza in tutta l'organizzazione (devsecops.vuln).
select m.id::text from members m where m.status = 'active' and exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and 'devsecops.vuln' = any(r.permissions)
    and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))));

-- name: StatementWaiting :many
-- I problemi aperti che la dichiarazione toglierà solo dopo la conferma, per applicazione.
select f.application_element_id::text as application_id, count(*)::int as findings from vuln_statements st
join findings f on f.tenant_id = st.tenant_id and (st.cve = f.cve or st.cve = any(f.aliases)) and (st.package is null or lower(st.package) = lower(coalesce(f.package, '')))
  and (st.application_id is null or st.application_id = f.application_element_id) and f.stage in ('open', 'taken', 'in_progress')
where st.id::text = sqlc.arg(id)::text and st.confirmed_at is null and f.application_element_id is not null and second_person_needed(f.severity, f.kev, st.created_at)
group by f.application_element_id order by count(*) desc;
