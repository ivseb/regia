-- name: Asks :many
-- Le domande delle applicazioni indicate; quelle chiuse solo da una data in poi.
select a.id::text as id, a.kind, a.application_id::text as application_id, coalesce(a.deployment_id::text, '')::text as deployment_id,
  coalesce(a.exception_id::text, '')::text as exception_id, a.message, coalesce(q.display_name, '')::text as asked_by, a.asked_at, a.reminded_at,
  a.answer, coalesce(r.display_name, '')::text as answered_by, a.answered_at, coalesce(c.display_name, '')::text as closed_by, a.closed_at, a.close_note
from security_asks a
left join members q on q.tenant_id = a.tenant_id and q.id = a.asked_by
left join members r on r.tenant_id = a.tenant_id and r.id = a.answered_by
left join members c on c.tenant_id = a.tenant_id and c.id = a.closed_by
where a.application_id = any(sqlc.arg(ids)::uuid[]) and (a.closed_at is null or a.closed_at >= sqlc.arg(since)::timestamptz)
order by coalesce(a.asked_at, a.closed_at) desc, a.id;

-- name: OpenAsk :one
select id::text as id, coalesce(reminded_at, asked_at)::timestamptz as last_at from security_asks
where kind = sqlc.arg(kind) and application_id = sqlc.arg(application_id)::uuid
  and deployment_id is not distinct from sqlc.narg(deployment_id)::uuid and exception_id is not distinct from sqlc.narg(exception_id)::uuid
  and closed_at is null and answered_at is null for update;

-- name: InsertAsk :exec
insert into security_asks (tenant_id, id, kind, application_id, deployment_id, exception_id, message, asked_by, asked_at)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(kind), sqlc.arg(application_id)::uuid, sqlc.narg(deployment_id)::uuid, sqlc.narg(exception_id)::uuid,
  sqlc.arg(message), sqlc.narg(asked_by)::uuid, sqlc.arg(at)::timestamptz);

-- name: RemindAsk :exec
update security_asks set reminded_at = sqlc.arg(at)::timestamptz, message = case when sqlc.arg(message)::text = '' then message else sqlc.arg(message)::text end
where id = sqlc.arg(id)::uuid;

-- name: AskByID :one
select a.kind, a.application_id::text as application_id, coalesce(a.asked_by::text, '')::text as asked_by, (a.answered_at is not null)::boolean as answered,
  (a.closed_at is not null)::boolean as closed, coalesce(x.requested_by::text, '')::text as requester
from security_asks a left join vuln_exceptions x on x.tenant_id = a.tenant_id and x.id = a.exception_id where a.id = sqlc.arg(id)::uuid for update of a;

-- name: AnswerAsk :exec
update security_asks set answer = sqlc.arg(answer), answered_by = sqlc.narg(member_id)::uuid, answered_at = sqlc.arg(at)::timestamptz where id = sqlc.arg(id)::uuid;

-- name: CloseReleaseAsks :execrows
update security_asks set closed_by = sqlc.narg(member_id)::uuid, closed_at = sqlc.arg(at)::timestamptz, close_note = sqlc.arg(note)
where deployment_id = sqlc.arg(deployment_id)::uuid and closed_at is null;

-- name: InsertSeenRelease :exec
insert into security_asks (tenant_id, id, kind, application_id, deployment_id, closed_by, closed_at, close_note)
values (app_tenant(), sqlc.arg(id)::uuid, 'release', sqlc.arg(application_id)::uuid, sqlc.arg(deployment_id)::uuid, sqlc.narg(member_id)::uuid,
  sqlc.arg(at)::timestamptz, sqlc.arg(note));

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

-- name: ApplicationContacts :many
-- Chi risponde dell'applicazione: il referente del team; senza referente, i suoi componenti.
select coalesce(t.manager_id, um.member_id)::text as id from ext_application a
join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join unit_members um on um.tenant_id = t.tenant_id and um.unit_id = t.id and t.manager_id is null
where a.element_id = sqlc.arg(id)::uuid and coalesce(t.manager_id, um.member_id) is not null group by 1;

-- name: LeadsTeams :one
select exists (select 1 from org_units where manager_id = sqlc.narg(member_id)::uuid and not archived);
