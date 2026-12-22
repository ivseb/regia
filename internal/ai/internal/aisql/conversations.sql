-- name: AssistantCatalog :many
select t.key, t.name, coalesce(o.category, 'todo')::text as category, o.name as phase
from element_types t
left join options o on o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id and not o.archived
where t.archived_at is null
order by t.key, o.ordinal, lower(o.name);

-- name: GraphElementTypes :many
select key, name from element_types order by key;

-- name: MemberNames :many
select display_name from members where status <> 'anonymized' limit 20000;

-- name: ConversationSummary :one
select summary, summary_upto from ai_conversations where id = $1;

-- name: SaveConversationSummary :exec
update ai_conversations set summary = $2, summary_upto = $3 where id = $1;

-- name: OwnedConversation :one
select id::text as id, title, created_at, updated_at from ai_conversations where id = $1 and member_id = $2;

-- name: MemberConversations :many
select id::text as id, title, created_at, updated_at from ai_conversations
where member_id = $1 order by updated_at desc limit 50;

-- name: ConversationMessages :many
select id::text as id, role, content, created_at from ai_messages
where conversation_id = $1 and seq >= $2 order by seq;

-- name: DeleteOwnedConversation :execrows
delete from ai_conversations where id = $1 and member_id = $2;

-- name: DeleteEmptyConversation :exec
delete from ai_conversations where id = sqlc.arg(id)::uuid and not exists
	(select 1 from ai_messages m where m.conversation_id = sqlc.arg(id)::uuid);

-- name: CreateConversation :one
insert into ai_conversations (tenant_id, id, member_id, title) values (app_tenant(), $1, $2, $3)
returning created_at, updated_at;

-- name: LastMessageSeq :one
select coalesce(max(seq), 0)::int from ai_messages where conversation_id = $1;

-- name: AddExchange :exec
insert into ai_messages (tenant_id, conversation_id, seq, role, content) values
	(app_tenant(), sqlc.arg(conversation_id), sqlc.arg(seq)::int, 'user', sqlc.arg(question)),
	(app_tenant(), sqlc.arg(conversation_id), sqlc.arg(seq)::int + 1, 'assistant', sqlc.arg(answer));

-- name: TouchConversation :one
update ai_conversations set updated_at = now() where id = $1 returning updated_at;

-- name: TenantsWithAIData :many
select tenant_id::text as tenant_id from ai_conversations union select tenant_id::text from ai_proposals where conversation_id is null;

-- name: PurgeExpiredConversations :execrows
delete from ai_conversations where updated_at < now() - make_interval(days =>
	coalesce((select retention_days from ai_settings where tenant_id = app_tenant()), 90));
