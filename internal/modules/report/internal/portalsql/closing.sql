-- name: CancelledStates :many
select o2.name from options o1 join options o2 on o2.tenant_id = o1.tenant_id and o2.option_set_id = o1.option_set_id
where o1.id = $1 and o2.category = 'cancelled';

-- name: CloseAsks :many
select c.id::text as id, c.created_at, coalesce(m.display_name, '') as requested_by, c.reason, coalesce(c.answer, '') as answer,
       coalesce(a.display_name, '') as answered_by, c.answered_at, c.answer_note
from request_closures c
left join members m on m.tenant_id = c.tenant_id and m.id = c.requested_by
left join members a on a.tenant_id = c.tenant_id and a.id = c.answered_by
where c.element_id = $1 order by c.created_at desc limit 2;

-- La richiesta è di chi la apre: segnalatore o richiedente. Stesso criterio del portale (requests.sql).
-- name: IsRequester :one
select exists (select 1 from elements e where e.id = sqlc.arg(element_id)
  and (e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id))));

-- name: AskClose :one
insert into request_closures (tenant_id, element_id, requested_by, reason)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(requested_by)::uuid, sqlc.arg(reason)) on conflict do nothing returning id::text;

-- name: OpenClose :one
select element_id::text as element_id, reason, requested_by from request_closures where id = $1 and answered_at is null for update;

-- name: AnswerClose :exec
update request_closures set answered_by = sqlc.narg(answered_by)::uuid, answered_at = now(), answer = sqlc.arg(answer)::text, answer_note = sqlc.arg(answer_note)
where id = sqlc.arg(id);
