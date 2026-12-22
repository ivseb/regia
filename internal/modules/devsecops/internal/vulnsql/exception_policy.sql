-- name: ExceptionPolicy :one
select id::text, rules from approval_policies where stage = sqlc.arg(stage) and active order by type_id nulls last limit 1;

-- name: ApproverRoleExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes));

-- name: ApproverBodyExists :one
select exists (select 1 from governance_bodies where kind = sqlc.arg(kind)::text and not archived);

-- name: ApproverMemberExists :one
select exists (select 1 from members where id::text = sqlc.arg(id) and status = 'active');

-- name: UpdateExceptionPolicyRules :execrows
update approval_policies set rules = sqlc.arg(rules) where stage = sqlc.arg(stage) and active;

-- name: InsertExceptionPolicy :exec
insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
values (app_tenant(), sqlc.arg(id), 'Approvazione delle eccezioni sulle vulnerabilità', null, sqlc.arg(stage), sqlc.arg(rules));
