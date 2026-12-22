-- name: PortalDrafts :many
select id::text as id, entry_key, type_key, title, data, step, created_at, updated_at from portal_drafts
where member_id = $1 order by updated_at desc limit 50;

-- name: DraftByID :one
select id::text as id, entry_key, type_key, title, data, step, created_at, updated_at from portal_drafts where id = $1;

-- name: DraftToSubmit :one
select id::text as id, entry_key, type_key, title, data, step, created_at, updated_at from portal_drafts
where id = sqlc.arg(id) and member_id = sqlc.arg(member_id) for update;

-- name: CountDrafts :one
select count(*) from portal_drafts where member_id = $1;

-- name: InsertDraft :exec
insert into portal_drafts (tenant_id, id, member_id, entry_key, type_key, title, data, step)
values (app_tenant(), sqlc.arg(id), sqlc.arg(member_id), sqlc.arg(entry_key), sqlc.arg(type_key), sqlc.arg(title), sqlc.arg(data), sqlc.arg(step));

-- name: UpdateDraft :execrows
update portal_drafts set entry_key = sqlc.arg(entry_key), type_key = sqlc.arg(type_key), title = sqlc.arg(title), data = sqlc.arg(data),
  step = sqlc.arg(step), updated_at = now()
where id = sqlc.arg(id) and member_id = sqlc.arg(member_id);

-- name: DeleteDraft :execrows
delete from portal_drafts where id = sqlc.arg(id) and member_id = sqlc.arg(member_id);

-- name: DeleteSubmittedDraft :exec
delete from portal_drafts where id = $1;

-- name: SpaceForType :one
select s.key from spaces s join space_types st on st.tenant_id = s.tenant_id and st.space_id = s.id
join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
where t.key = $1 and not s.archived order by s.created_at limit 1;
