-- name: ListDueOrgRules :many
select r.id::text as id, r.when_expr, r.recipients, r.email, r.message, pd.name as process
from process_versions pv
join org_notification_rules r on r.tenant_id = pv.tenant_id and r.process_id = pv.process_id
join process_definitions pd on pd.tenant_id = r.tenant_id and pd.id = r.process_id
where pv.id = @version_id::uuid and r.enabled and r.event = @event::text and (r.stage = '' or r.stage = @stage::text)
order by r.email desc, r.created_at, r.id;

-- name: ListRoleHolders :many
select sh.member_id, sh.group_id
from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = @element_id::uuid and r.key = any(@roles::text[]) and assignment_active(sh.valid_from, sh.expires_at);

-- name: ListOrgRules :many
select r.id::text as id, pd.key::text as process_key, pd.name as process_name, r.event, r.stage, r.when_expr, r.recipients, r.email, r.message, r.enabled,
       case when true then (select m.display_name from members m where m.id = r.created_by) end as created_by_name,
       r.created_at, r.updated_at, r.process_id::text as process_id
from org_notification_rules r join process_definitions pd on pd.tenant_id = r.tenant_id and pd.id = r.process_id
where sqlc.narg(process)::text is null or pd.id::text = sqlc.narg(process)::text or pd.key = sqlc.narg(process)::text
order by pd.name, r.created_at, r.id;

-- name: GetOrgRule :many
select r.id::text as id, pd.key::text as process_key, pd.name as process_name, r.event, r.stage, r.when_expr, r.recipients, r.email, r.message, r.enabled,
       case when true then (select m.display_name from members m where m.id = r.created_by) end as created_by_name,
       r.created_at, r.updated_at, r.process_id::text as process_id
from org_notification_rules r join process_definitions pd on pd.tenant_id = r.tenant_id and pd.id = r.process_id
where r.id::text = @id::text;

-- name: ListActiveBodyChoices :many
select id::text as key, name from governance_bodies where not archived order by name;

-- name: ListOrgProcessOptions :many
select pd.key::text as key, pd.name, (select et.key from element_types et where et.tenant_id = pd.tenant_id and et.id = pd.type_id)::text as type_key,
    coalesce((
        select array_agg(ph.value->>'name' order by ph.ord)
        from (select id from process_versions where process_id = pd.id order by (status = 'published') desc, number desc limit 1) v
        join process_versions pv on pv.id = v.id,
        jsonb_array_elements(coalesce(pv.definition->'phases', '[]'::jsonb)) with ordinality as ph(value, ord)
    ), '{}')::text[] as phases
from process_definitions pd where not pd.archived and (@process::text = '' or pd.key = @process::text or pd.id::text = @process::text)
order by pd.name;

-- name: NameGroups :many
select id::text as id, name from groups where id::text = any(@ids::text[]);

-- name: NameMembers :many
select id::text as id, display_name as name from members where id::text = any(@ids::text[]);

-- name: NameBodies :many
select id::text as id, name from governance_bodies where id::text = any(@ids::text[]);

-- name: NameObjectRoles :many
select key::text as id, name from roles where 'object' = any(scopes) and key = any(@keys::text[]);

-- name: ProcessHasPhase :one
select exists (select 1 from process_versions pv,
    jsonb_array_elements(coalesce(pv.definition->'phases', '[]'::jsonb)) ph
    where pv.process_id = @process_id::uuid and ph->>'name' = @phase::text) as ok;

-- name: GroupIDExists :one
select exists (select 1 from groups where id = @id::uuid) as ok;

-- name: ActiveMemberExists :one
select exists (select 1 from members where id = @id::uuid and status = 'active') as ok;

-- name: ActiveBodyExists :one
select exists (select 1 from governance_bodies where id = @id::uuid and not archived) as ok;

-- name: ObjectRoleKeyExists :one
select exists (select 1 from roles where 'object' = any(scopes) and key = @key::text) as ok;

-- name: InsertOrgRule :one
insert into org_notification_rules (tenant_id, process_id, event, stage, when_expr, recipients, email, message, enabled, created_by, updated_by)
    values (app_tenant(), @process_id::uuid, @event::text, @stage::text, @when_expr::text, @recipients::jsonb, @email::boolean, @message::text, @enabled::boolean,
            sqlc.narg(member_id)::uuid, sqlc.narg(member_id)::uuid)
    returning id::text as id;

-- name: UpdateOrgRule :exec
update org_notification_rules set event = @event::text, stage = @stage::text, when_expr = @when_expr::text, recipients = @recipients::jsonb, email = @email::boolean,
    message = @message::text, enabled = @enabled::boolean, updated_by = sqlc.narg(member_id)::uuid, updated_at = now() where id = @id::uuid;

-- name: DeleteOrgRule :exec
delete from org_notification_rules where id = @id::uuid;
