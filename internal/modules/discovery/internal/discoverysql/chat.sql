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
