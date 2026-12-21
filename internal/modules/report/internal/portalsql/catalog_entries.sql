-- name: StoredEntries :many
select id::text as id, key, label, description, category, icon, type_key, position, active,
  coalesce(group_id::text, '') as group_id, form, draft, published_at,
  coalesce((select m.display_name from members m where m.tenant_id = portal_entries.tenant_id and m.id = published_by), '') as published_by
from portal_entries order by position, lower(label), key;

-- name: InGroup :one
select (sqlc.arg(group_id)::uuid in (select member_groups(sqlc.arg(member_id))))::bool;

-- name: EnsureEntry :exec
insert into portal_entries (tenant_id, id, key, label, description, icon, type_key, position, active, form, published_at, updated_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(label), sqlc.arg(description), sqlc.arg(icon), sqlc.arg(type_key), sqlc.arg(position), true,
  sqlc.arg(form), now(), sqlc.narg(updated_by))
on conflict (tenant_id, key) do nothing;

-- name: ActiveTypeName :one
select name from element_types where key = $1 and archived_at is null;

-- name: EntryKeyTaken :one
select exists (select 1 from portal_entries where key = $1);

-- name: CreateEntry :exec
insert into portal_entries (tenant_id, id, key, label, description, category, icon, type_key, position, form, published_at, updated_by, published_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(label), sqlc.arg(description), sqlc.arg(category), sqlc.arg(icon), sqlc.arg(type_key),
  (select coalesce(max(position), -1) + 1 from portal_entries), sqlc.arg(form), now(), sqlc.narg(member_id), sqlc.narg(member_id));

-- name: EnablePortalForType :exec
update element_types set portal_enabled = true, updated_at = now() where key = $1 and not portal_enabled;

-- name: GroupExists :one
select exists (select 1 from groups where id = $1);

-- name: UpdateEntry :exec
update portal_entries set label = sqlc.arg(label), description = sqlc.arg(description), category = sqlc.arg(category), icon = sqlc.arg(icon),
  active = sqlc.arg(active), group_id = nullif(sqlc.arg(group_id)::text, '')::uuid, draft = coalesce(sqlc.narg(draft)::jsonb, draft),
  updated_by = sqlc.narg(updated_by), updated_at = now()
where key = sqlc.arg(key);

-- name: PublishEntry :execrows
update portal_entries set form = draft, draft = null, published_at = now(), published_by = sqlc.narg(member_id), updated_by = sqlc.narg(member_id), updated_at = now()
where key = sqlc.arg(key) and draft is not null;

-- name: EnablePortalForEntryType :exec
update element_types set portal_enabled = true, updated_at = now()
where not portal_enabled and key = (select type_key from portal_entries where key = sqlc.arg(key)::text);

-- name: DiscardEntryDraft :exec
update portal_entries set draft = null, updated_at = now() where key = $1;

-- name: ReorderEntries :exec
update portal_entries e set position = k.ord - 1 from unnest(sqlc.arg(keys)::text[]) with ordinality as k(key, ord)
where e.key = k.key;
