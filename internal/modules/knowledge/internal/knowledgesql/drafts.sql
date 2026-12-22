-- name: ListDrafts :many
select d.id::text as id, s.key as space, coalesce(e.ref,'')::text as page, d.parent_ref as parent, d.template, d.title, d.note, d.revision, d.base_version, d.updated_at, ''::text as body
from kb_private_drafts d
join spaces s on s.tenant_id=d.tenant_id and s.id=d.space_id
left join elements e on e.tenant_id=d.tenant_id and e.id=d.page_id
where d.author_id=sqlc.arg(member_id)::uuid and (d.page_id is null or (e.ref is not null and e.deleted_at is null and e.space_id=d.space_id
and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))) and d.space_id=any(sqlc.arg(space_ids)::uuid[])
order by d.updated_at desc;

-- name: GetDraft :one
select d.id::text as id, s.key as space, coalesce(e.ref,'')::text as page, d.parent_ref as parent, d.template, d.title, d.note, d.revision, d.base_version, d.updated_at, d.body
from kb_private_drafts d
join spaces s on s.tenant_id=d.tenant_id and s.id=d.space_id
left join elements e on e.tenant_id=d.tenant_id and e.id=d.page_id
where d.author_id=sqlc.arg(member_id)::uuid and (d.page_id is null or (e.ref is not null and e.deleted_at is null and e.space_id=d.space_id
and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))) and d.id::text=sqlc.arg(id)::text;

-- name: LockDraft :one
select d.id::text as id, s.key as space, coalesce(e.ref,'')::text as page, d.parent_ref as parent, d.template, d.title, d.note, d.revision, d.base_version, d.updated_at, d.body
from kb_private_drafts d
join spaces s on s.tenant_id=d.tenant_id and s.id=d.space_id
left join elements e on e.tenant_id=d.tenant_id and e.id=d.page_id
where d.author_id=sqlc.arg(member_id)::uuid and (d.page_id is null or (e.ref is not null and e.deleted_at is null and e.space_id=d.space_id
and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))) and d.id::text=sqlc.arg(id)::text
for update of d;

-- name: MemberNameByID :one
select display_name from members where id = sqlc.arg(member_id)::uuid;

-- name: InsertDraft :one
insert into kb_private_drafts(tenant_id,author_id,space_id,page_id,parent_ref,template,title,body,note,base_version)
values(app_tenant(),sqlc.arg(author_id)::uuid,sqlc.arg(space_id)::uuid,sqlc.narg(page_id)::uuid,sqlc.arg(parent_ref)::text,sqlc.arg(template)::text,
  sqlc.arg(title)::text,sqlc.arg(body)::text,sqlc.arg(note)::text,sqlc.arg(base_version)::int)
on conflict do nothing returning id::text;

-- name: UpdateDraft :exec
update kb_private_drafts set title=sqlc.arg(title),body=sqlc.arg(body),note=sqlc.arg(note),revision=revision+1,updated_at=now()
where id=sqlc.arg(id)::uuid and author_id=sqlc.arg(author_id)::uuid;

-- name: DeleteDraft :execrows
delete from kb_private_drafts where author_id=sqlc.arg(author_id)::uuid and id::text=sqlc.arg(id)::text and revision=sqlc.arg(revision)::int;
