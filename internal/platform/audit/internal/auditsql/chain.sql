-- name: AppendEvent :exec
select audit_append(sqlc.arg(action), sqlc.arg(entity_type), sqlc.narg(entity_id)::uuid, sqlc.arg(payload)::jsonb,
	sqlc.narg(actor_account)::uuid, sqlc.narg(actor_member)::uuid, sqlc.narg(ip)::inet);

-- name: LockChain :exec
select pg_advisory_xact_lock(hashtextextended('mytrack.audit:' || coalesce(app_tenant()::text, 'platform'), 0));

-- name: ChainStatus :one
select entries, broken_seq, last_seq, last_hash from audit_chain_status();
