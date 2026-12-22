-- name: HasSigned :one
select exists (select 1 from fix_attempt_decisions where attempt_id = sqlc.arg(attempt_id) and member_id = sqlc.arg(member_id)::uuid and level = sqlc.arg(level)::text
	and at >= coalesce(sqlc.narg(asked_at), '-infinity'::timestamptz));

-- name: LockFix :exec
select 1 from fix_attempts where id = sqlc.arg(id) for update;

-- name: InsertFixDecision :exec
insert into fix_attempt_decisions (tenant_id, attempt_id, member_id, decision, level, note, at)
values (app_tenant(), sqlc.arg(attempt_id), sqlc.arg(member_id), sqlc.arg(decision), sqlc.arg(level), sqlc.arg(note), sqlc.arg(at));

-- name: RejectFix :exec
update fix_attempts set rejected = true, approval_decided_at = sqlc.arg(at) where id = sqlc.arg(id);

-- name: ApproveFixLevel :exec
update fix_attempts set approved_level = verdict, approval_decided_at = sqlc.arg(at) where id = sqlc.arg(id);

-- name: WithdrawFix :exec
update fix_attempts set status = 'withdrawn', withdrawn_at = sqlc.arg(at), withdrawn_by = sqlc.narg(actor_id), withdraw_note = sqlc.arg(note) where id = sqlc.arg(id);

-- name: InsertFixEvents :exec
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
select app_tenant(), f.id, sqlc.arg(at), sqlc.narg(actor_id)::uuid, sqlc.arg(kind)::text, f.stage, f.stage, sqlc.arg(note)::text from findings f
where f.id in (select finding_id from fix_attempt_findings where attempt_id = sqlc.arg(attempt_id));
