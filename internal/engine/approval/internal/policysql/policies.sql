-- name: PublishedProcesses :many
select pd.key, pd.name, pd.type_id::text as type_id, pv.definition
from process_definitions pd
join process_versions pv on pv.tenant_id = pd.tenant_id and pv.process_id = pd.id and pv.status = 'published'
where not pd.archived order by pd.priority, lower(pd.name);

-- name: PolicyManagers :many
select case when o.group_id is not null or o.holder_unit_id is not null then 'group' else 'person' end::text as kind,
		coalesce(g.name, m.display_name, u.name)::text as name,
		case when o.group_id is not null then (select count(*) from group_effective_members(o.group_id))::int
		     when o.holder_unit_id is not null then (select count(*) from unit_members um where um.unit_id = o.holder_unit_id
		       and (um.valid_to is null or um.valid_to >= current_date))::int
		     else 1 end::int as people
from config_assignments o
left join groups g on g.tenant_id = o.tenant_id and g.id = o.group_id
left join members m on m.tenant_id = o.tenant_id and m.id = o.member_id
left join org_units u on u.tenant_id = o.tenant_id and u.id = o.holder_unit_id
where o.area = 'approvals' and ((o.kind = '' and o.key = '') or (o.kind = 'approval_policy' and o.key = sqlc.arg(policy_id)::text))
order by o.kind = '', lower(coalesce(g.name, m.display_name, u.name));

-- name: OrgRoles :many
select r.id::text as id, r.name, r.permissions from roles r where r.scopes && array['org', 'unit'] order by lower(r.name);

-- name: RoleHolderGroups :many
select distinct g.name from role_assignments ra
join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
where ra.role_id::text = any(sqlc.arg(role_ids)::text[]) and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null order by g.name;

-- name: ActivePolicies :many
select p.id::text as id, p.name, p.stage, coalesce(t.key, '')::text as type_key, coalesce(p.type_id::text, '')::text as type_id, p.version, p.updated_at, um.display_name as updated_by_name,
	(select count(*) from approval_requests rq where rq.tenant_id = p.tenant_id and rq.policy_id = p.id and rq.status = 'pending') as open_requests
from approval_policies p
left join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
left join members um on um.tenant_id = p.tenant_id and um.id = p.updated_by
where p.active and (sqlc.narg(stage)::text is null or p.stage = sqlc.narg(stage)::text)
order by p.stage like '@%', lower(p.stage), p.type_id nulls last, p.name;

-- name: PolicyByID :one
select p.id::text as id, p.name, p.stage, coalesce(t.key, '')::text as type_key, coalesce(p.type_id::text, '')::text as type_id, p.version, p.updated_at, um.display_name as updated_by_name,
	(select count(*) from approval_requests rq where rq.tenant_id = p.tenant_id and rq.policy_id = p.id and rq.status = 'pending') as open_requests
from approval_policies p
left join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
left join members um on um.tenant_id = p.tenant_id and um.id = p.updated_by
where p.id = $1;

-- name: PolicyByIDForUpdate :one
select p.id::text as id, p.name, p.stage, coalesce(t.key, '')::text as type_key, coalesce(p.type_id::text, '')::text as type_id, p.version, p.updated_at, um.display_name as updated_by_name,
	(select count(*) from approval_requests rq where rq.tenant_id = p.tenant_id and rq.policy_id = p.id and rq.status = 'pending') as open_requests
from approval_policies p
left join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
left join members um on um.tenant_id = p.tenant_id and um.id = p.updated_by
where p.id = $1
for update of p;

-- name: PolicyRules :one
select rules from approval_policies where id = $1;

-- name: SnapshotPolicyByID :exec
insert into approval_policy_versions (tenant_id, policy_id, version, name, rules, created_by, created_at, replaced_by)
select tenant_id, id, version, name, rules, updated_by, updated_at, sqlc.narg(member_id)::uuid from approval_policies where id = sqlc.arg(id)
on conflict do nothing;

-- name: BumpPolicyByID :exec
update approval_policies set version = version + 1, updated_at = now(), updated_by = sqlc.narg(member_id)::uuid where id = sqlc.arg(id);

-- name: SnapshotPoliciesByStage :exec
insert into approval_policy_versions (tenant_id, policy_id, version, name, rules, created_by, created_at, replaced_by)
select tenant_id, id, version, name, rules, updated_by, updated_at, sqlc.narg(member_id)::uuid from approval_policies where stage = sqlc.arg(stage)
on conflict do nothing;

-- name: BumpPoliciesByStage :exec
update approval_policies set version = version + 1, updated_at = now(), updated_by = sqlc.narg(member_id)::uuid where stage = sqlc.arg(stage);

-- name: SetPolicyRules :exec
update approval_policies set rules = $2 where id = $1;

-- name: ActiveStagePolicyExists :one
select exists (select 1 from approval_policies where stage = $1 and active);

-- name: StagePolicyExists :one
select exists (select 1 from approval_policies where stage = $1);

-- name: InsertStagePolicy :exec
insert into approval_policies (tenant_id, id, name, stage, rules, updated_at, updated_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name), sqlc.arg(stage), sqlc.arg(rules), now(), sqlc.narg(updated_by)::uuid);

-- name: InsertEnsuredStagePolicy :exec
insert into approval_policies (tenant_id, id, name, stage, rules, updated_at)
values (app_tenant(), $1, $2, $3, $4, now());

-- name: PolicyHistory :many
select p.version, true as current, m.display_name as by_name, p.updated_at as at, null::text as replaced_by_name, null::timestamptz as replaced_at, p.rules
from approval_policies p left join members m on m.tenant_id = p.tenant_id and m.id = p.updated_by
where p.id = $1
union all
select v.version, false, cm.display_name, v.created_at, rm.display_name, v.replaced_at, v.rules
from approval_policy_versions v
left join members cm on cm.tenant_id = v.tenant_id and cm.id = v.created_by
left join members rm on rm.tenant_id = v.tenant_id and rm.id = v.replaced_by
where v.policy_id = $1
order by 1 desc;

-- name: RequestRules :one
select coalesce(
	(select v.rules from approval_requests rq
	 join approval_policy_versions v on v.tenant_id = rq.tenant_id and v.policy_id = rq.policy_id and v.version = rq.policy_version
	 where rq.id = sqlc.arg(request_id)::uuid),
	(select rules from approval_policies where id = sqlc.arg(policy_id)::uuid))::jsonb as rules;

-- name: ReplaceUntouchedPolicyRules :execrows
update approval_policies set rules = sqlc.arg(rules)::jsonb
where stage = sqlc.arg(stage)::text and version = 1 and rules = sqlc.arg(untouched)::jsonb;

-- name: HasAutomaticRule :one
-- Qualche regola attiva della politica ha scelto «nessuna firma».
select exists (select 1 from approval_policies where stage = sqlc.arg(stage)::text and active
  and jsonb_path_exists(rules, '$.rules[*] ? (@.automatic == true)'))::boolean;
