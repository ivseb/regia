-- name: Chats :many
select id::text as id, title, own_notes, company, changed as at from discovery_chats where discovery_id=sqlc.arg(discovery_id)::uuid order by changed desc limit 50;

-- name: Chat :one
select id::text as id, title, own_notes, company, changed as at from discovery_chats where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid;

-- name: InsertChat :exec
insert into discovery_chats(discovery_id,id,title,own_notes,company) values(sqlc.arg(discovery_id)::uuid,sqlc.arg(id)::uuid,sqlc.arg(title),sqlc.arg(own_notes)::boolean,sqlc.arg(company)::boolean);

-- name: Messages :many
select seq, question, answer, at from discovery_messages where discovery_id=sqlc.arg(discovery_id)::uuid and chat_id=sqlc.arg(chat_id)::uuid order by seq desc limit 200;

-- name: AddMessage :one
with touched as (update discovery_chats set changed=now() where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(chat_id)::uuid returning id)
insert into discovery_messages(discovery_id,chat_id,seq,question,answer)
select sqlc.arg(discovery_id)::uuid, t.id, coalesce((select max(seq) from discovery_messages where discovery_id=sqlc.arg(discovery_id)::uuid and chat_id=t.id),0)+1, sqlc.arg(question), sqlc.arg(answer)::jsonb from touched t returning seq;

-- name: DeleteChat :execrows
delete from discovery_chats where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid;

-- name: CloseDraft :execrows
update discovery_messages m set answer=m.answer||jsonb_build_object('closed',true,'saved',sqlc.arg(saved)::jsonb)
where m.discovery_id=sqlc.arg(discovery_id)::uuid and m.chat_id=sqlc.arg(chat_id)::uuid and m.seq=sqlc.arg(seq)::int and not coalesce((m.answer->>'closed')::boolean,false)
and m.seq=(select max(x.seq) from discovery_messages x where x.discovery_id=m.discovery_id and x.chat_id=m.chat_id);

-- name: BeatMessage :execrows
update discovery_messages set at=now() where discovery_id=sqlc.arg(discovery_id)::uuid and chat_id=sqlc.arg(chat_id)::uuid and seq=sqlc.arg(seq)::int and answer->>'state'='running';

-- name: FinishMessage :execrows
update discovery_messages set at=now(), answer=sqlc.arg(answer)::jsonb where discovery_id=sqlc.arg(discovery_id)::uuid and chat_id=sqlc.arg(chat_id)::uuid and seq=sqlc.arg(seq)::int and answer->>'state'='running';

-- name: StopMessage :execrows
delete from discovery_messages where discovery_id=sqlc.arg(discovery_id)::uuid and chat_id=sqlc.arg(chat_id)::uuid and seq=sqlc.arg(seq)::int and answer->>'state'='running';

-- name: DropUnanswered :exec
delete from discovery_messages where discovery_id=sqlc.arg(discovery_id)::uuid and chat_id=sqlc.arg(chat_id)::uuid and answer->>'state' is not null;

-- name: DeleteEmptyChat :exec
delete from discovery_chats c where c.discovery_id=sqlc.arg(discovery_id)::uuid and c.id=sqlc.arg(id)::uuid and not exists (select from discovery_messages m where m.discovery_id=c.discovery_id and m.chat_id=c.id);

-- name: Replies :many
select distinct on (m.answer->>'on') m.chat_id::text as chat_id, m.seq, m.question, m.answer, m.at from discovery_messages m
where m.discovery_id=sqlc.arg(discovery_id)::uuid and m.answer->>'on' is not null
and m.seq=(select max(x.seq) from discovery_messages x where x.discovery_id=m.discovery_id and x.chat_id=m.chat_id)
order by m.answer->>'on', m.at desc;
