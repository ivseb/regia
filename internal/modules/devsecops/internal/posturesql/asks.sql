-- name: Asks :many
-- Le domande delle applicazioni indicate; quelle chiuse solo da una data in poi.
select a.id::text as id, a.kind, a.application_id::text as application_id, coalesce(a.deployment_id::text, '')::text as deployment_id,
  coalesce(a.exception_id::text, '')::text as exception_id, a.message, coalesce(q.display_name, '')::text as asked_by, a.asked_at, a.reminded_at,
  a.answer, coalesce(r.display_name, '')::text as answered_by, a.answered_at, coalesce(c.display_name, '')::text as closed_by, a.closed_at, a.close_note,
  coalesce(a.asked_by::text, '')::text as asked_by_id, a.problems, a.due_on, coalesce(k.display_name, '')::text as taken_by, a.taken_at, coalesce(d.display_name, '')::text as done_by, a.done_at,
  a.wanted_on, a.said, a.reply, a.found_at, a.found_where, a.outcome,
  coalesce(v.version, '')::text as version, coalesce(x.number, 0)::int as waiver
from security_asks a
left join members q on q.tenant_id = a.tenant_id and q.id = a.asked_by
left join members r on r.tenant_id = a.tenant_id and r.id = a.answered_by
left join members c on c.tenant_id = a.tenant_id and c.id = a.closed_by
left join members k on k.tenant_id = a.tenant_id and k.id = a.taken_by
left join members d on d.tenant_id = a.tenant_id and d.id = a.done_by
left join deployments v on v.tenant_id = a.tenant_id and v.id = a.deployment_id
left join vuln_exceptions x on x.tenant_id = a.tenant_id and x.id = a.exception_id
where a.application_id = any(sqlc.arg(ids)::uuid[]) and (a.closed_at is null or a.closed_at >= sqlc.arg(since)::timestamptz)
order by coalesce(a.asked_at, a.closed_at) desc, a.id;

-- name: OpenAsk :one
-- La richiesta non ancora chiusa della stessa cosa. Correggere un'applicazione è la stessa richiesta comunque la si sia fatta.
select id::text as id, coalesce(reminded_at, asked_at)::timestamptz as last_at, (answered_at is not null)::boolean as answered, problems from security_asks
where kind = any(sqlc.arg(kinds)::text[]) and application_id = sqlc.arg(application_id)::uuid
  and deployment_id is not distinct from sqlc.narg(deployment_id)::uuid and exception_id is not distinct from sqlc.narg(exception_id)::uuid
  and closed_at is null order by asked_at desc nulls last, id limit 1 for update;

-- name: InsertAsk :exec
insert into security_asks (tenant_id, id, kind, application_id, deployment_id, exception_id, message, asked_by, asked_at, problems, due_on)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(kind), sqlc.arg(application_id)::uuid, sqlc.narg(deployment_id)::uuid, sqlc.narg(exception_id)::uuid,
  sqlc.arg(message), sqlc.narg(asked_by)::uuid, sqlc.arg(at)::timestamptz, sqlc.arg(problems)::jsonb, sqlc.narg(due_on)::date);

-- name: RemindAsk :exec
-- Un sollecito aggiunge ciò che nel frattempo è comparso.
update security_asks set reminded_at = sqlc.arg(at)::timestamptz, message = case when sqlc.arg(message)::text = '' then message else sqlc.arg(message)::text end,
  problems = sqlc.arg(problems)::jsonb, due_on = coalesce(due_on, sqlc.narg(due_on)::date)
where id = sqlc.arg(id)::uuid;

-- name: AskByID :one
select a.kind, a.application_id::text as application_id, a.due_on, a.wanted_on, (a.taken_at is not null)::boolean as taken, (a.done_at is not null)::boolean as done, coalesce(a.asked_by::text, '')::text as asked_by, (a.answered_at is not null)::boolean as answered,
  (a.closed_at is not null)::boolean as closed, coalesce(x.requested_by::text, '')::text as requester
from security_asks a left join vuln_exceptions x on x.tenant_id = a.tenant_id and x.id = a.exception_id where a.id = sqlc.arg(id)::uuid for update of a;

-- name: AnswerAsk :exec
update security_asks set answer = sqlc.arg(answer), answered_by = sqlc.narg(member_id)::uuid, answered_at = sqlc.arg(at)::timestamptz where id = sqlc.arg(id)::uuid;

-- name: CloseReleaseAsks :execrows
update security_asks set closed_by = sqlc.narg(member_id)::uuid, closed_at = sqlc.arg(at)::timestamptz, close_note = sqlc.arg(note), outcome = 'seen'
where deployment_id = sqlc.arg(deployment_id)::uuid and closed_at is null;

-- name: InsertSeenRelease :exec
insert into security_asks (tenant_id, id, kind, application_id, deployment_id, closed_by, closed_at, close_note, outcome)
values (app_tenant(), sqlc.arg(id)::uuid, 'release', sqlc.arg(application_id)::uuid, sqlc.arg(deployment_id)::uuid, sqlc.narg(member_id)::uuid,
  sqlc.arg(at)::timestamptz, sqlc.arg(note), 'seen');

-- name: DeploymentApplication :one
select coalesce(application_element_id::text, '')::text from deployments where id = sqlc.arg(id)::uuid;

-- name: WaiverForDecision :one
select x.application_id::text as application_id, x.status, x.until, coalesce(x.approval_request_id::text, '')::text as approval_request_id,
  coalesce(x.requested_by::text, '')::text as requested_by,
  coalesce((select array_agg(st.id::text order by st.ordinal, st.id) from approval_steps st where st.tenant_id = x.tenant_id and st.request_id = x.approval_request_id
    and st.decision = 'pending'), '{}')::text[] as step_ids
from vuln_exceptions x where x.id = sqlc.arg(id)::uuid for update of x;

-- name: ShortenWaiver :exec
update vuln_exceptions set until = sqlc.arg(until)::date where id = sqlc.arg(id)::uuid and until > sqlc.arg(until)::date;

-- name: LeadsTeams :one
select exists (select 1 from org_units where manager_id = sqlc.narg(member_id)::uuid and not archived);
