-- name: Turns :many
select t.n, m.display_name as author, t.author_id::text as author_id, t.said, t.unknown, t.file_name, t.file_text, t.reply, t.question, t.about, t.choices, t.ask_who, t.ask_text, t.at
  from guided_turns t join members m on m.tenant_id = t.tenant_id and m.id = t.author_id
  where t.draft_id = sqlc.arg(draft_id)::uuid order by t.n;

-- name: InsertTurn :exec
insert into guided_turns(draft_id, n, author_id, said, unknown, file_name, file_text, reply, question, about, choices, ask_who, ask_text, cost_usd)
  values(sqlc.arg(draft_id)::uuid, sqlc.arg(n)::int, sqlc.arg(author_id)::uuid, sqlc.arg(said)::text, sqlc.arg(unknown)::boolean, sqlc.arg(file_name)::text, sqlc.arg(file_text)::text,
    sqlc.arg(reply)::text, sqlc.arg(question)::text, sqlc.arg(about)::text, sqlc.arg(choices)::text[], sqlc.arg(ask_who)::text, sqlc.arg(ask_text)::text, sqlc.arg(cost_usd)::float8);

-- name: EditedFields :many
select distinct field from guided_edits where draft_id = sqlc.arg(draft_id)::uuid;
