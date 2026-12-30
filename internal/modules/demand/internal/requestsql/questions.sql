-- name: QuestionsOf :many
select q.id, q.question, q.who, q.member_id, m.display_name as member_name, q.asked_at, q.answer, q.answered_at,
       a.display_name as answered_name
from request_questions q
left join members m on m.tenant_id = q.tenant_id and m.id = q.member_id
left join members a on a.tenant_id = q.tenant_id and a.id = q.answered_by
where q.element_id = sqlc.arg(element_id)::uuid
order by (q.answer is not null), q.asked_at, q.id;

-- name: QuestionsToAnswer :many
-- Le domande affidate al membro e ancora senza risposta, sulle richieste aperte.
select q.id::text as id, q.element_id::text as element_id, q.question, a.display_name as asked_name, q.asked_at
from request_questions q
join elements e on e.tenant_id = q.tenant_id and e.id = q.element_id and e.deleted_at is null and e.resolved_at is null and not e.is_draft
     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members a on a.tenant_id = q.tenant_id and a.id = q.asked_by
where q.member_id = sqlc.arg(member_id)::uuid and q.answer is null
order by q.asked_at, q.id limit 200;

-- name: AddQuestion :exec
insert into request_questions (id, element_id, question, who, member_id, asked_by, asked_at)
values (sqlc.arg(id)::uuid, sqlc.arg(element_id)::uuid, sqlc.arg(question), sqlc.arg(who), sqlc.narg(member_id)::uuid,
        sqlc.narg(asked_by)::uuid, clock_timestamp());

-- name: QuestionOwner :one
select element_id::text as element_id, question, member_id, asked_by, answer from request_questions
where id = sqlc.arg(id)::uuid for update;

-- name: AssignQuestion :exec
update request_questions set question = sqlc.arg(question), who = sqlc.arg(who), member_id = sqlc.narg(member_id)::uuid
where id = sqlc.arg(id)::uuid;

-- name: AnswerQuestion :exec
update request_questions set answer = sqlc.narg(answer)::text,
    answered_by = case when sqlc.narg(answer)::text is null then null else sqlc.narg(answered_by)::uuid end,
    answered_at = case when sqlc.narg(answer)::text is null then null else now() end
where id = sqlc.arg(id)::uuid;

-- name: DropQuestion :exec
delete from request_questions where id = sqlc.arg(id)::uuid;

-- name: MembersNamed :many
select id::text as id from members where lower(display_name) = lower(sqlc.arg(name)) and status = 'active' limit 2;

-- name: RequestOrigin :one
select d.id::text as id, d.title from discovery_publications p join discoveries d on d.tenant_id = p.tenant_id and d.id = p.discovery_id
where p.request_id = sqlc.arg(element_id)::uuid and discovery_visible(d.id)
order by p.at desc limit 1;

-- name: MemberName :one
select display_name from members where id = sqlc.arg(id)::uuid;
