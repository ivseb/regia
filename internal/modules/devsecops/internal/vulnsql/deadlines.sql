-- name: RecomputeDeadlines :execrows
-- Scadenza e team dei problemi da correggere; il team scelto a mano non si tocca.
update findings f set sla_days = d.days, due_at = d.due_at,
  team_id = case when sqlc.arg(auto_assign)::boolean and not f.team_manual then d.owner_team_id else f.team_id end
from vuln_deadlines(sqlc.arg(matrix)::jsonb, sqlc.arg(dora_percent)::int, sqlc.arg(exposed_percent)::int, sqlc.arg(exposure_field)::text, sqlc.arg(exposure_values)::text[],
  sqlc.narg(exploited_days)::int, sqlc.narg(secret_days)::int, sqlc.narg(service_id)::uuid) d
where d.finding_id = f.id and (f.sla_days is distinct from d.days or f.due_at is distinct from d.due_at
  or (sqlc.arg(auto_assign)::boolean and not f.team_manual and f.team_id is distinct from d.owner_team_id));

-- name: DeadlinePreview :many
-- Quante vulnerabilità cadono in ogni casella della tabella con queste regole; le «info» restano fuori, come nel cruscotto.
select d.severity::text as severity, d.criticality::text as criticality, count(distinct d.vuln_key)::int as open,
  (count(distinct d.vuln_key) filter (where d.due_at is null))::int as no_sla,
  (count(distinct d.vuln_key) filter (where d.due_at < sqlc.arg(now)::pg_catalog.timestamptz))::int as overdue,
  (count(distinct d.vuln_key) filter (where d.due_at >= sqlc.arg(now)::pg_catalog.timestamptz and d.due_at < sqlc.arg(now)::pg_catalog.timestamptz + sqlc.arg(soon_days)::int * interval '1 day'))::int as soon
from vuln_deadlines(sqlc.arg(matrix)::jsonb, sqlc.arg(dora_percent)::int, sqlc.arg(exposed_percent)::int, sqlc.arg(exposure_field)::text, sqlc.arg(exposure_values)::text[],
  sqlc.narg(exploited_days)::int, sqlc.narg(secret_days)::int, null) d
where d.severity <> 'info' group by d.severity, d.criticality;

-- name: DeadlinePreviewApplications :many
-- Le applicazioni che avrebbero più scadute.
select e.ref::text as ref, e.title, count(distinct d.vuln_key)::int as overdue
from vuln_deadlines(sqlc.arg(matrix)::jsonb, sqlc.arg(dora_percent)::int, sqlc.arg(exposed_percent)::int, sqlc.arg(exposure_field)::text, sqlc.arg(exposure_values)::text[],
  sqlc.narg(exploited_days)::int, sqlc.narg(secret_days)::int, null) d
join findings f on f.id = d.finding_id
join elements e on e.tenant_id = f.tenant_id and e.id = f.application_element_id
where d.due_at < sqlc.arg(now)::pg_catalog.timestamptz
group by e.ref, e.title order by overdue desc, e.title limit 5;
