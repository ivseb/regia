-- name: ProposalsOfConversation :many
select id::text as id, tool, summary, status, coalesce(error, '')::text as error, coalesce(input->'_refs', '[]')::jsonb as refs, result, created_at
from ai_proposals where conversation_id = sqlc.arg(conversation_id)::uuid;

-- name: ProposalByID :many
select id::text as id, tool, summary, status, coalesce(error, '')::text as error, coalesce(input->'_refs', '[]')::jsonb as refs, result, created_at
from ai_proposals where id = $1;

-- name: PendingMCPProposals :many
select id::text as id, tool, summary, status, coalesce(error, '')::text as error, coalesce(input->'_refs', '[]')::jsonb as refs, result, created_at
from ai_proposals
where conversation_id is null and feature is null and member_id = $1 and status = 'pending'
order by created_at desc limit 20;

-- name: SaveProposal :exec
insert into ai_proposals (tenant_id, id, conversation_id, member_id, tool, input, summary, feature)
values (app_tenant(), sqlc.arg(id), sqlc.narg(conversation_id), sqlc.arg(member_id), sqlc.arg(tool), sqlc.arg(input), sqlc.arg(summary), sqlc.narg(feature));

-- name: LockOwnProposal :one
select tool, input, coalesce(conversation_id::text, '')::text as conversation_id, status, coalesce(feature, '')::text as feature from ai_proposals
where id = $1 and member_id = $2 for update;

-- name: RejectProposal :exec
update ai_proposals set status = 'rejected', decided_at = now() where id = $1;

-- name: FailProposal :exec
update ai_proposals set status = 'failed', error = $2, decided_at = now() where id = $1 and status = 'pending';

-- name: ApplyProposal :exec
update ai_proposals set status = 'applied', result = $2, decided_at = now() where id = $1 and status = 'pending';

-- name: PurgeExpiredMCPProposals :exec
delete from ai_proposals where conversation_id is null and created_at < now() - make_interval(days =>
	coalesce((select retention_days from ai_settings where tenant_id = app_tenant()), 90));
