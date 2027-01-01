-- name: AddAsk :one
insert into budget_asks (origin, source_id, element_id, project_id, delta_cents, extra_days, reason, asked_by)
values (sqlc.arg(origin), sqlc.arg(source_id), sqlc.arg(element_id), sqlc.arg(project_id)::uuid, sqlc.arg(delta_cents), sqlc.arg(extra_days), sqlc.arg(reason), sqlc.narg(asked_by))
returning id;

-- name: LockAsk :one
select * from budget_asks where id::text = sqlc.arg(id)::text for update;

-- name: OpenAskOfSource :one
select * from budget_asks where source_id = $1 and status in ('to_send', 'submitted') for update;

-- name: OpenAskOfBudget :one
select * from budget_asks where budget_id = sqlc.arg(budget_id)::uuid and status in ('to_send', 'submitted') for update;

-- name: OpenAsksOfWork :many
select * from budget_asks where (project_id = sqlc.arg(element_id)::uuid or element_id = sqlc.arg(element_id)::uuid) and status in ('to_send', 'submitted') order by asked_at for update;

-- name: SetAskDelta :exec
update budget_asks set delta_cents = sqlc.arg(delta_cents), reason = sqlc.arg(reason) where id = sqlc.arg(id);

-- name: SetAskBudget :exec
update budget_asks set budget_id = sqlc.narg(budget_id), element_id = sqlc.arg(element_id), base_cents = sqlc.narg(base_cents) where id = sqlc.arg(id);

-- name: BlockAsk :exec
update budget_asks set status = 'to_send', blocked_code = sqlc.arg(code)::text, blocked_params = sqlc.arg(params) where id = sqlc.arg(id);

-- name: SubmitAsk :exec
update budget_asks set status = 'submitted', blocked_code = null, blocked_params = null where id = $1;

-- name: CloseAsk :exec
update budget_asks set status = sqlc.arg(status), granted_cents = sqlc.narg(granted_cents), decision_note = sqlc.arg(note), decided_by = sqlc.narg(decided_by),
  decided_at = now(), blocked_code = null, blocked_params = null where id = sqlc.arg(id);

-- name: AskToFill :one
-- Una domanda ferma dello stesso elemento che questa versione, scritta a mano, copre già.
select * from budget_asks where element_id = $1 and status = 'to_send' and budget_id is null and delta_cents > 0 and delta_cents <= sqlc.arg(added_cents)::bigint
order by asked_at limit 1 for update;

-- name: WorkClosed :one
-- Il progetto o l'elemento che ha il budget è stato annullato.
select exists (select 1 from elements e join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
  where e.id in (sqlc.arg(element_id)::uuid, sqlc.arg(project_id)::uuid) and o.category = 'cancelled')::boolean as closed;

-- name: AsksOfWork :many
-- Le domande di un progetto o di una richiesta: quelle aperte e quelle decise da poco.
select a.*, coalesce(m.display_name, '')::text as asked_by_name, b.approval_request_id
from budget_asks a left join members m on m.tenant_id = a.tenant_id and m.id = a.asked_by
left join budgets b on b.tenant_id = a.tenant_id and b.id = a.budget_id and b.status = 'submitted'
where (a.project_id = sqlc.arg(element_id)::uuid or a.element_id = sqlc.arg(element_id)::uuid
    or a.project_id in (select r.project_id from project_requests r where r.request_id = sqlc.arg(element_id)::uuid))
  and a.status <> 'withdrawn' and (a.decided_at is null or a.decided_at > now() - interval '30 days')
order by a.asked_at desc limit 20;

-- name: AskOfRequest :one
select a.*, coalesce(m.display_name, '')::text as asked_by_name, coalesce(case when p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id) then p.ref end, '')::text as project_key,
  coalesce(case when p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id) then p.title end, '')::text as project_title
from budget_asks a join budgets b on b.tenant_id = a.tenant_id and b.id = a.budget_id
left join members m on m.tenant_id = a.tenant_id and m.id = a.asked_by
left join elements p on p.tenant_id = a.tenant_id and p.id = a.project_id
where b.approval_request_id = sqlc.arg(request_id)::uuid;

-- name: AsksToSend :many
select a.id, a.element_id, e.ref, e.title, coalesce(m.display_name, '')::text as asked_by_name, a.reason, a.delta_cents, a.asked_at, a.blocked_code, a.blocked_params
from budget_asks a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members m on m.tenant_id = a.tenant_id and m.id = a.asked_by
where a.status = 'to_send' order by a.asked_at limit 50;
