-- name: ProcessVersionRef :one
select process_id::text as process_id, number from process_versions where id = @version_id::uuid;

-- name: GroupIDByName :one
select id::text from groups where lower(name) = lower(@name::text);

-- name: ElementRoleHolders :many
select sh.member_id, sh.group_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = @element_id::uuid and r.key = @role::text and assignment_active(sh.valid_from, sh.expires_at);

-- name: InsertAutomationComment :exec
insert into comments (tenant_id, id, element_id, author_id, body, body_text)
values (app_tenant(), @id::uuid, @element_id::uuid, sqlc.narg(author_id)::uuid, @body::jsonb, @body_text::text);

-- name: RelationTypeID :one
select id::text from relation_types where key = @key::text;

-- name: PlainElementTypeExists :one
select exists (select 1 from element_types where key = @key::text and extension is null);

-- name: InsertRelationIfMissing :exec
insert into relations (tenant_id, type_id, source_id, target_id, created_by)
values (app_tenant(), @type_id::uuid, @source_id::uuid, @target_id::uuid, sqlc.narg(created_by)::uuid) on conflict do nothing;

-- name: ActiveWebhookID :one
select id::text from webhooks where lower(name) = lower(@name::text) and active;

-- name: InsertWebhookOutbox :exec
insert into outbox_events (tenant_id, kind, payload) values (app_tenant(), 'webhook', @payload::jsonb);

-- name: ElementStateName :one
select coalesce(o.name, '')::text from elements e
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id where e.id = @element_id::uuid;

-- name: TypeHasField :one
select exists (select 1 from type_fields tf join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
    where tf.type_id = @type_id::uuid and tf.space_id is null and f.key = @key::text);

-- name: LinkedTypeChecks :one
select exists (select 1 from element_types where key = @type_key::text and archived_at is null) as type_ok,
       exists (select 1 from element_types where key = @type_key::text and extension is null) as plain,
       exists (select 1 from relation_types where key = @relation_key::text) as relation_ok;

-- name: ActiveSpaceExists :one
select exists (select 1 from spaces where key = @key::text and not archived);

-- name: WebhookNameExists :one
select exists (select 1 from webhooks where lower(name) = lower(@name::text));

-- name: TenantTimezone :one
select coalesce((select default_timezone from tenants where id = app_tenant()), '')::text;
