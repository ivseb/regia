-- name: SignerHolders :many
select coalesce(coalesce(sh.member_id, um.member_id)::text, '')::text as member_id, coalesce(sh.group_id::text, '')::text as group_id
from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
cross join lateral signer_assignments(rq.element_id, r.id, coalesce(st.approver_level, 'element'), st.approver_level_unit_id) sh
left join unit_members um on um.tenant_id = sh.tenant_id and um.unit_id = sh.holder_unit_id
	and (um.valid_to is null or um.valid_to >= current_date)
where st.id = $1 and (sh.member_id is not null or sh.group_id is not null or um.member_id is not null);

-- name: GroupMemberIDs :many
select m::text from group_effective_members(sqlc.arg(group_id)::uuid) m;

-- name: HasSignedAny :one
select exists (select 1 from approval_step_signatures where step_id = sqlc.arg(step_id) and member_id::text = any(sqlc.arg(members)::text[]));

-- name: HasSignedBy :one
select exists (select 1 from approval_step_signatures
	where step_id = sqlc.arg(step_id) and coalesce(signed_by, member_id) = sqlc.arg(member_id)::uuid);

-- name: InsertSignature :execrows
insert into approval_step_signatures (tenant_id, step_id, member_id, decision, comment, conditions, signed_by)
values (app_tenant(), sqlc.arg(step_id), sqlc.arg(member_id), sqlc.arg(decision), sqlc.narg(comment), sqlc.narg(conditions), sqlc.arg(signed_by)::uuid)
on conflict do nothing;

-- name: StepSignatures :many
select decision, coalesce(conditions, '')::text as conditions from approval_step_signatures where step_id = $1 order by signed_at, member_id;

-- name: RefreshAssignees :exec
select approval_refresh_assignees($1);

-- name: StepModes :many
select st.id::text as id, coalesce(st.mode, '')::text as mode, (st.approver_role_key is not null)::boolean as everyone
from approval_steps st where st.id::text = any(sqlc.arg(ids)::text[]);

-- name: SignaturesOfSteps :many
select sg.step_id::text as step_id, coalesce(a.display_name, m.display_name)::text as name, coalesce(sg.signed_by, sg.member_id)::text as member_id
from approval_step_signatures sg
join members m on m.tenant_id = sg.tenant_id and m.id = sg.member_id
left join members a on a.tenant_id = sg.tenant_id and a.id = sg.signed_by
where sg.step_id::text = any(sqlc.arg(ids)::text[]) order by sg.signed_at, m.display_name;

-- name: RoleSignerLevel :one
select level, unit_id::text as unit_id from role_signer_level(sqlc.narg(element_id)::uuid, sqlc.arg(role_key)::text);

-- name: RoleSignerLevelsAbove :many
select level, coalesce(unit_id::text, '')::text as unit_id from role_signer_levels(sqlc.arg(element_id)::uuid, sqlc.arg(role_key)::text) order by ord;

-- name: StepLevel :one
select coalesce(approver_level, 'element')::text as level, approver_level_unit_id as unit_id from approval_steps where id = $1;

-- name: SetStepLevel :exec
update approval_steps set approver_level = sqlc.arg(level)::text, approver_level_unit_id = sqlc.narg(unit_id) where id = sqlc.arg(step_id);

-- name: SetStepLevelFrom :exec
update approval_steps set approver_level_from = sqlc.arg(level_from)::text, approver_level_from_unit_id = sqlc.narg(unit_id_from) where id = sqlc.arg(step_id);

-- name: ResetStepLevel :exec
update approval_steps set approver_level = sqlc.arg(level)::text, approver_level_unit_id = sqlc.narg(unit_id),
	approver_level_from = null, approver_level_from_unit_id = null where id = sqlc.arg(step_id);

-- name: BlockedRoleSteps :many
select st.id, st.approver_role_key, rq.element_id::text as element_id,
	coalesce(st.approver_level, 'element')::text as level, coalesce(st.approver_level_unit_id::text, '')::text as unit_id
from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
where st.request_id = $1 and rq.status = 'pending' and rq.element_id is not null
  and st.decision = 'pending' and st.approver_role_key is not null and st.approver_level is not null
  and st.ordinal = (select min(o.ordinal) from approval_steps o where o.request_id = $1 and o.decision = 'pending');

-- name: ActiveDelegates :many
select d.to_member_id::text from delegations d
where d.from_member_id = $1 and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to;
