-- name: TakeAsk :exec
update security_asks set taken_by = sqlc.narg(member_id)::uuid, taken_at = sqlc.arg(at)::timestamptz, said = sqlc.arg(said) where id = sqlc.arg(id)::uuid;

-- name: FinishAsk :exec
-- Fatta: chi la fa l'ha anche presa in carico. Ciò che un controllo aveva trovato prima non vale più.
update security_asks set done_by = sqlc.narg(member_id)::uuid, done_at = sqlc.arg(at)::timestamptz, said = sqlc.arg(said), found_at = null, found_where = '{}', wanted_on = null,
  taken_by = coalesce(taken_by, sqlc.narg(member_id)::uuid), taken_at = coalesce(taken_at, sqlc.arg(at)::timestamptz)
where id = sqlc.arg(id)::uuid;

-- name: WantTime :exec
update security_asks set wanted_on = sqlc.arg(wanted_on)::date, said = sqlc.arg(said), taken_by = coalesce(taken_by, sqlc.narg(member_id)::uuid),
  taken_at = coalesce(taken_at, sqlc.arg(at)::timestamptz) where id = sqlc.arg(id)::uuid;

-- name: SettleTime :exec
update security_asks set due_on = case when sqlc.arg(granted)::boolean then wanted_on else due_on end, wanted_on = null, reply = sqlc.arg(reply) where id = sqlc.arg(id)::uuid;

-- name: CloseAsk :exec
update security_asks set closed_by = sqlc.narg(member_id)::uuid, closed_at = sqlc.arg(at)::timestamptz, outcome = sqlc.arg(outcome), close_note = sqlc.arg(note), wanted_on = null
where id = sqlc.arg(id)::uuid;

-- name: AsksToConfirm :many
-- Le richieste che può chiudere un controllo, e le domande su una deroga già decisa. Con un servizio, solo quelle della sua applicazione.
select a.id::text as id, a.kind, a.application_id::text as application_id, a.problems, a.asked_at, a.done_at, coalesce(a.asked_by::text, '')::text as asked_by,
  coalesce(x.status, '')::text as waiver
from security_asks a left join vuln_exceptions x on x.tenant_id = a.tenant_id and x.id = a.exception_id
where a.closed_at is null and a.kind <> 'release'
  and (sqlc.narg(service_id)::uuid is null or a.application_id = (select s.application_element_id from services s where s.id = sqlc.narg(service_id)::uuid))
  and (sqlc.narg(ask_id)::uuid is null or a.id = sqlc.narg(ask_id)::uuid)
order by a.asked_at, a.id;

-- name: BounceAsk :exec
-- Data per fatta, ma un controllo la trova ancora: torna a chi la deve correggere.
update security_asks set done_by = null, done_at = null, found_at = sqlc.arg(at)::timestamptz, found_where = sqlc.arg(places)::text[] where id = sqlc.arg(id)::uuid;

-- name: ProblemStages :many
-- I problemi gravi di ogni applicazione che si contano ancora, e quelli su cui qualcuno ha deciso.
select f.application_element_id::text as application_id, coalesce(nullif(f.cve, ''), f.rule_ref, f.id::text)::text as cve,
  bool_or(f.stage in ('open', 'taken', 'in_progress'))::boolean as open, bool_or(f.stage in ('exception', 'false_positive', 'not_affected'))::boolean as decided
from findings f where f.application_element_id = any(sqlc.arg(ids)::uuid[]) and (f.kev or f.severity = 'critical') and f.stage <> 'closed'
group by 1, 2;

-- name: ApplicationsIAnswerFor :many
-- Le applicazioni, fra quelle indicate, di cui risponde la persona: il referente del team; senza referente, i suoi componenti di oggi.
select a.element_id::text from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where a.element_id = any(sqlc.arg(ids)::uuid[]) and (t.manager_id = sqlc.narg(member_id)::uuid or (t.manager_id is null and exists (
  select 1 from unit_members um where um.tenant_id = t.tenant_id and um.unit_id = t.id and um.member_id = sqlc.narg(member_id)::uuid
    and (um.valid_to is null or um.valid_to >= current_date))));

-- name: FinishedWaivers :many
-- I rischi accettati o rifiutati da una data in poi.
select x.id::text as id, x.number, x.application_id::text as application_id, x.status, x.until, coalesce(q.display_name, '')::text as requested_by,
  coalesce(x.requested_by::text, '')::text as requested_by_id, x.requested_at, coalesce(x.closed_at, x.decided_at)::timestamptz as decided_at,
  coalesce((select array_agg(distinct f.package) from findings f where f.tenant_id = x.tenant_id and f.exception_id = x.id and coalesce(f.package, '') <> ''), '{}')::text[] as packages
from vuln_exceptions x left join members q on q.tenant_id = x.tenant_id and q.id = x.requested_by
where x.application_id = any(sqlc.arg(ids)::uuid[]) and x.status in ('approved', 'rejected') and x.decided_at >= sqlc.arg(since)::timestamptz
order by x.decided_at desc, x.id;

-- name: Runs :many
-- Ciò che si è fatto partire da un pulsante, con l'esito.
select r.id::text as id, r.number, r.kind, r.application_element_id::text as application_id, s.name as service, r.package, r.environment, r.status, r.reason,
  coalesce(r.run_url, '')::text as run_url, coalesce(m.display_name, '')::text as requested_by, coalesce(r.requested_by::text, '')::text as requested_by_id, r.created_at, r.finished_at
from ops_requests r
join services s on s.tenant_id = r.tenant_id and s.id = r.service_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.requested_by
where r.application_element_id = any(sqlc.arg(ids)::uuid[]) and r.created_at >= sqlc.arg(since)::timestamptz
order by r.created_at desc, r.id;

-- name: ProblemsToSetAside :many
-- I problemi gravi ancora da correggere di una libreria, o quello solo indicato se non viene da una libreria.
select f.id::text as id, coalesce(nullif(f.cve, ''), f.rule_ref, f.id::text)::text as cve
from findings f where f.application_element_id = sqlc.arg(application_id)::uuid and (f.kev or f.severity = 'critical') and f.stage in ('open', 'taken', 'in_progress')
  and case when sqlc.arg(package)::text <> '' then f.package = sqlc.arg(package)::text
    else coalesce(f.package, '') = '' and coalesce(nullif(f.cve, ''), f.rule_ref, f.id::text) = sqlc.arg(problem)::text end
order by f.first_seen, f.id;
