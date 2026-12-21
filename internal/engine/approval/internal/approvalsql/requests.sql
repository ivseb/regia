-- name: HasControlledDocs :one
select exists(select 1 from responsibility_rules where rules->>'controlled_docs'='true');

-- name: PageVersion :one
select version from kb_pages where element_id = $1;

-- name: InsertRequest :exec
insert into approval_requests (tenant_id, id, element_id, policy_id, stage, subject, amount_cents, requested_by, policy_version, title, controlled_version)
values (app_tenant(), sqlc.arg(id), sqlc.narg(element_id), sqlc.narg(policy_id), sqlc.arg(stage), sqlc.arg(subject), sqlc.narg(amount_cents), sqlc.narg(requested_by),
	(select version from approval_policies where id = sqlc.narg(policy_id)), sqlc.arg(title), sqlc.narg(controlled_version));

-- name: GroupActiveMembers :one
select g.name, (select count(*) from group_effective_members(g.id) gm(member_id)
	join members m on m.tenant_id = g.tenant_id and m.id = gm.member_id and m.status = 'active')::bigint as active
from groups g where g.id::text = $1;

-- name: InsertStep :exec
insert into approval_steps (tenant_id, id, request_id, ordinal, parallel_group,
	approver_member_id, approver_body_id, approver_role_key, approver_group_id, mode, review_exclusions,
	approver_level, approver_level_unit_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(request_id), sqlc.arg(ordinal), sqlc.arg(ordinal), sqlc.narg(member_id), sqlc.narg(body_id), sqlc.narg(role_key),
	sqlc.narg(group_id), sqlc.arg(mode), sqlc.arg(exclusions)::text[]::uuid[], sqlc.narg(level), sqlc.narg(unit_id));

-- name: RequestBodies :many
select distinct approver_body_id::text from approval_steps where request_id = $1 and approver_body_id is not null;

