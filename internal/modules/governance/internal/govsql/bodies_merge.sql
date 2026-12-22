-- name: MergeHead :one
select b.name, b.kind, b.archived, b.chair_id, b.secretary_id, c.display_name as chair_name
from governance_bodies b left join members c on c.tenant_id = b.tenant_id and c.id = b.chair_id where b.id = sqlc.arg(id);

-- name: MergeCountMembers :one
select count(*)::int from governance_body_members m where m.body_id = sqlc.arg(from_id)::uuid
and not exists (select 1 from governance_body_members x where x.body_id = sqlc.arg(into_id)::uuid and x.member_id = m.member_id);

-- name: MergeCountGroups :one
select count(*)::int from governance_body_groups g where g.body_id = sqlc.arg(from_id)::uuid
and not exists (select 1 from governance_body_groups x where x.body_id = sqlc.arg(into_id)::uuid and x.group_id = g.group_id);

-- name: MergeCountMeetings :one
select count(*)::int from meetings where body_id = sqlc.arg(from_id)::uuid;

-- name: MergeCountBookings :one
select count(*)::int from meeting_bookings k join meetings m on m.tenant_id = k.tenant_id and m.id = k.meeting_id
where m.body_id = sqlc.arg(from_id)::uuid and k.status = 'booked';

-- name: MergeCountProposals :one
select count(*)::int from meeting_proposals where body_id = sqlc.arg(from_id)::uuid;

-- name: MergeCountOpenSteps :one
select count(*)::int from approval_steps where approver_body_id = sqlc.arg(from_id)::uuid and decision = 'pending';

-- name: MergeCountRules :one
select count(*)::int from approval_policies where rules::text like '%' || sqlc.arg(from_id)::text || '%';

-- name: MergeCountOwners :one
select count(*)::int from config_assignments where kind = 'governance_body' and key = sqlc.arg(from_id)::text;

-- name: MergeMembers :exec
insert into governance_body_members (tenant_id, body_id, member_id, voting)
select tenant_id, sqlc.arg(into_id)::uuid, member_id, voting from governance_body_members where body_id = sqlc.arg(from_id)::uuid
on conflict (tenant_id, body_id, member_id) do update set voting = governance_body_members.voting or excluded.voting;

-- name: MergeDeleteMembers :exec
delete from governance_body_members where body_id = sqlc.arg(from_id)::uuid;

-- name: MergeGroups :exec
insert into governance_body_groups (tenant_id, body_id, group_id, voting)
select tenant_id, sqlc.arg(into_id)::uuid, group_id, voting from governance_body_groups where body_id = sqlc.arg(from_id)::uuid
on conflict (tenant_id, body_id, group_id) do update set voting = governance_body_groups.voting or excluded.voting;

-- name: MergeDeleteGroups :exec
delete from governance_body_groups where body_id = sqlc.arg(from_id)::uuid;

-- name: MergeMoveMeetings :exec
update meetings set body_id = sqlc.arg(into_id)::uuid where body_id = sqlc.arg(from_id)::uuid;

-- name: MergeMoveProposals :exec
update meeting_proposals set body_id = sqlc.arg(into_id)::uuid where body_id = sqlc.arg(from_id)::uuid;

-- name: MergeMoveAssignees :exec
update approval_step_assignees set body_id = sqlc.arg(into_id)::uuid where body_id = sqlc.arg(from_id)::uuid;

-- name: MergeMoveSteps :exec
update approval_steps set approver_body_id = sqlc.arg(into_id)::uuid where approver_body_id = sqlc.arg(from_id)::uuid;

-- name: MergeDropDuplicateOwners :exec
delete from role_assignments o where o.config_kind = 'governance_body' and o.config_key = sqlc.arg(from_id)::text and exists (select 1 from role_assignments x
where x.tenant_id = o.tenant_id and x.role_id = o.role_id and x.config_kind = o.config_kind and x.config_key = sqlc.arg(into_id)::text and x.revoked_at is null
and x.member_id is not distinct from o.member_id and x.group_id is not distinct from o.group_id and x.holder_unit_id is not distinct from o.holder_unit_id);

-- name: MergeMoveOwners :exec
update role_assignments set config_key = sqlc.arg(into_id)::text where config_kind = 'governance_body' and config_key = sqlc.arg(from_id)::text;

-- name: MergeRenamePolicies :exec
update approval_policies set rules = replace(rules::text, sqlc.arg(from_id)::text, sqlc.arg(into_id)::text)::jsonb where rules::text like '%' || sqlc.arg(from_id)::text || '%';

-- name: MergeRenamePolicyVersions :exec
update approval_policy_versions set rules = replace(rules::text, sqlc.arg(from_id)::text, sqlc.arg(into_id)::text)::jsonb where rules::text like '%' || sqlc.arg(from_id)::text || '%';

-- name: MergeSecretary :exec
update governance_bodies set secretary_id = sqlc.arg(secretary_id) where id = sqlc.arg(id);

-- name: MergeArchive :exec
update governance_bodies set archived = true,
description = case when description = '' then sqlc.arg(note)::text else description || E'\n' || sqlc.arg(note)::text end where id = sqlc.arg(id);

-- name: MergeChairVoting :exec
insert into governance_body_members (tenant_id, body_id, member_id, voting)
select tenant_id, id, chair_id, true from governance_bodies where id = sqlc.arg(id) and chair_id is not null
on conflict (tenant_id, body_id, member_id) do update set voting = true;
