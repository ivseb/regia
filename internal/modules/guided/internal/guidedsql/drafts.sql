-- name: SetEnabled :exec
insert into guided_settings(enabled) values(sqlc.arg(enabled)::boolean) on conflict (tenant_id) do update set enabled=excluded.enabled;

-- name: IsEnabled :one
select exists(select from guided_settings where enabled)::boolean as enabled;

-- name: Summaries :many
select d.id::text as id, left(coalesce(nullif(d.answers->>'title',''),d.answers->>'idea',''),110)::text as title, d.stage, m.display_name as owner, d.updated_at,
  (d.published_id is not null)::boolean as published, coalesce(d.request_id::text,'')::text as source
  from guided_drafts d join members m on m.id=d.owner_id
  where (d.owner_id=sqlc.arg(member_id)::uuid or d.collaborators @> array[sqlc.arg(member_id)::uuid]) and
   (d.stage='idea' or not exists(select from tenant_modules where module='projects' and not enabled))
  order by d.updated_at desc limit 100;

-- name: ReadDraft :one
select d.id::text as id,d.owner_id::text as owner,d.stage,coalesce(d.request_id::text,'')::text as request_id,coalesce(e.ref,'')::text as published,d.revision,d.answers,
  coalesce(pd.id::text,'')::text as portal_id,coalesce(pd.entry_key,'')::text as entry
 from guided_drafts d left join elements e on e.id=d.published_id
 left join portal_drafts pd on pd.id=d.portal_id and pd.tenant_id=d.tenant_id
 where d.id=sqlc.arg(id)::uuid and (d.stage='idea' or not exists(select from tenant_modules where module='projects' and not enabled)) and (d.owner_id=sqlc.arg(member_id)::uuid or sqlc.arg(member_id)::uuid=any(d.collaborators) or sqlc.arg(see_all)::boolean);

-- name: ReadDraftForUpdate :one
select d.id::text as id,d.owner_id::text as owner,d.stage,coalesce(d.request_id::text,'')::text as request_id,coalesce(e.ref,'')::text as published,d.revision,d.answers,
  coalesce(pd.id::text,'')::text as portal_id,coalesce(pd.entry_key,'')::text as entry
 from guided_drafts d left join elements e on e.id=d.published_id
 left join portal_drafts pd on pd.id=d.portal_id and pd.tenant_id=d.tenant_id
 where d.id=sqlc.arg(id)::uuid and (d.stage='idea' or not exists(select from tenant_modules where module='projects' and not enabled)) and (d.owner_id=sqlc.arg(member_id)::uuid or sqlc.arg(member_id)::uuid=any(d.collaborators) or sqlc.arg(see_all)::boolean) for update of d;

-- name: PreviousAnswers :one
select answers from guided_drafts where published_id=sqlc.arg(published_id)::uuid limit 1;

-- name: InsertDraft :one
insert into guided_drafts(owner_id,stage,request_id,answers) values(sqlc.arg(owner_id),sqlc.arg(stage)::text,nullif(sqlc.arg(source)::text,'')::uuid,sqlc.arg(answers)) on conflict do nothing returning id::text as id;

-- name: DraftOfRequest :one
select id::text as id from guided_drafts where request_id=sqlc.arg(request)::uuid and (owner_id=sqlc.arg(member_id)::uuid or sqlc.arg(member_id)::uuid=any(collaborators) or sqlc.arg(see_all)::boolean);

-- name: InsertFirstEdit :exec
insert into guided_edits(draft_id,revision,author_id,field,content) values(sqlc.arg(draft_id),1,sqlc.arg(author_id),'idea',sqlc.arg(idea)::text);

-- name: DeleteDraft :exec
delete from guided_drafts where id=sqlc.arg(id);

-- name: InviteCollaborator :execrows
update guided_drafts set collaborators=array_append(collaborators,sqlc.arg(member_id)::uuid) where id=sqlc.arg(draft_id)::uuid and not (sqlc.arg(member_id)::uuid=any(collaborators)) and cardinality(collaborators)<12 and exists(select from members where id=sqlc.arg(member_id)::uuid and status='active' and member_type in ('requester','standard'));

-- name: RemoveCollaborator :execrows
update guided_drafts set collaborators=array_remove(collaborators,sqlc.arg(member_id)::uuid) where id=sqlc.arg(draft_id)::uuid and sqlc.arg(member_id)::uuid=any(collaborators);

-- name: SetPortalDraft :exec
update guided_drafts set portal_id=sqlc.arg(portal_id)::uuid where id=sqlc.arg(id);

-- name: SetPublished :exec
update guided_drafts set published_id=sqlc.arg(published_id)::uuid where id=sqlc.arg(id);

-- name: SaveRevision :exec
update guided_drafts set revision=sqlc.arg(revision)::int,answers=sqlc.arg(answers),updated_at=now() where id=sqlc.arg(id);

-- name: InsertEdit :exec
insert into guided_edits(draft_id,revision,author_id,field,content) values(sqlc.arg(draft_id),sqlc.arg(revision)::int,sqlc.arg(author_id),sqlc.arg(field)::text,sqlc.arg(content)::text);

-- name: People :many
select m.id::text as id,m.display_name as name from guided_drafts d join members m on m.id=any(d.collaborators) or m.id=d.owner_id where d.id=sqlc.arg(draft_id) order by m.id=d.owner_id desc,m.display_name;

-- name: RecentEdits :many
select e.revision,m.display_name as author,e.field,e.content as text,e.at from guided_edits e join members m on m.id=e.author_id where e.draft_id=sqlc.arg(draft_id) order by revision desc limit 25;
