-- name: Clarifications :many
select c.id::text as id, c.kind, c.question, coalesce(q.display_name, '') as asked_by, c.asked_at, coalesce(c.answer, '') as answer,
       coalesce(a.display_name, '') as answered_by, c.answered_at
from clarifications c
left join members q on q.tenant_id = c.tenant_id and q.id = c.asked_by
left join members a on a.tenant_id = c.tenant_id and a.id = c.answered_by
where c.element_id = $1 order by c.asked_at, c.id;

-- name: Requesters :many
select m.id::text as id, m.display_name from members m
where m.id in (select e.reporter_id from elements e where e.id = $1 and e.reporter_id is not null
  union select sh.member_id from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    where sh.element_id = $1 and r.key = 'requester' and sh.member_id is not null)
  and m.status = 'active' order by m.display_name;

-- name: AskClarification :one
insert into clarifications (tenant_id, element_id, kind, question, asked_by) values (app_tenant(), sqlc.arg(element_id), 'ask', sqlc.arg(question), sqlc.narg(asked_by)::uuid)
returning id::text;

-- name: OpenAsk :one
select element_id::text as element_id, asked_by from clarifications where id = $1 and kind = 'ask' and answered_at is null for update;

-- name: AskExists :one
select exists (select 1 from clarifications where id = $1 and kind = 'ask');

-- name: AnswerAsk :exec
update clarifications set answer = sqlc.arg(answer)::text, answered_by = sqlc.narg(answered_by)::uuid, answered_at = now() where id = sqlc.arg(id);

-- name: LastStateActor :one
select a.actor_id from activities a where a.element_id = $1 and a.kind = 'state' order by a.created_at desc, a.id desc limit 1;

-- name: AnswerReturn :one
insert into clarifications (tenant_id, element_id, kind, question, asked_by, asked_at, answer, answered_by, answered_at)
values (app_tenant(), sqlc.arg(element_id), 'return', sqlc.arg(question), sqlc.narg(asked_by)::uuid, sqlc.arg(asked_at), sqlc.arg(answer)::text, sqlc.narg(answered_by)::uuid, now())
on conflict (tenant_id, element_id, asked_at) where kind = 'return' do update set answer = excluded.answer, answered_by = excluded.answered_by, answered_at = excluded.answered_at
returning id::text;
