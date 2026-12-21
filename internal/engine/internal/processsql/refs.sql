-- name: ObjectRoleKeys :many
select key from roles where 'object' = any(scopes);

-- name: ApprovalPolicyExists :one
select exists (select 1 from approval_policies where active and lower(stage) = lower(@stage::text)
    and (type_id = @type_id::uuid or type_id is null));

-- name: TypeFieldExists :one
select exists (select 1 from type_fields tf join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
    where tf.type_id = @type_id::uuid and tf.space_id is null and f.key = @key::text);

-- name: ReviewTypeExists :one
select exists (select 1 from review_types where key = @key::text);

-- name: GroupExists :one
select exists (select 1 from groups where lower(name) = lower(@name::text));

-- name: GroupHasActiveMembers :one
select exists(select 1 from groups g cross join lateral group_effective_members(g.id) gm(member_id) join members m on m.id=gm.member_id and m.status='active' where lower(g.name)=lower(@name::text));

-- name: ListObjectRolesByName :many
select key, name from roles where 'object' = any(scopes) order by name;

-- name: ListGroupsForEditor :many
select id::text as key, name from groups order by lower(name);

-- name: ListApprovalPoliciesForType :many
select p.id::text as id, p.name, p.stage, coalesce(t.key, '')::text as type_key, p.rules
from approval_policies p left join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where p.active and (p.type_id = @type_id::uuid or p.type_id is null)
order by lower(p.stage), p.type_id nulls last, p.name;

-- name: ListLinkableTypes :many
select key, name from element_types where archived_at is null and extension is null order by lower(name);

-- name: ListRelationTypes :many
select key, outward_name as name from relation_types order by lower(outward_name);

-- name: ListActiveSpaces :many
select key, name from spaces where not archived order by lower(name);

-- name: ListWebhookNames :many
select name from webhooks where name <> '' order by lower(name);

-- name: ListSpaceKeysOfType :many
select s.key from space_types st join spaces s on s.tenant_id = st.tenant_id and s.id = st.space_id
where st.type_id = @type_id::uuid order by s.key;

-- name: ListUsedRoleKeysOfType :many
select distinct r.key from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id
where e.type_id = @type_id::uuid and e.deleted_at is null;

-- name: LatestSampleElementOfType :one
select id from elements where type_id = @type_id::uuid and deleted_at is null and not is_draft
order by updated_at desc limit 1;
