-- name: Topics :many
select t.id::text as id, t.title, t.known, t.state, t.cites, t.position, t.rev, m.display_name as name, t.changed as at
from discovery_topics t join members m on m.tenant_id=t.tenant_id and m.id=t.editor_id
where t.discovery_id=sqlc.arg(discovery_id)::uuid order by t.position, t.added, t.id;

-- name: InsertTopic :exec
insert into discovery_topics(discovery_id,id,title,known,state,cites,position,editor_id)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(id)::uuid,sqlc.arg(title),sqlc.arg(known),sqlc.arg(state),sqlc.arg(cites)::text[],
 (select coalesce(max(position),0)+1 from discovery_topics where discovery_id=sqlc.arg(discovery_id)::uuid),app_member());

-- name: UpdateTopic :execrows
update discovery_topics set title=sqlc.arg(title),known=sqlc.arg(known),state=sqlc.arg(state),cites=sqlc.arg(cites)::text[],editor_id=app_member(),rev=rev+1,changed=now()
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int;

-- name: DeleteTopic :execrows
delete from discovery_topics where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int;

-- name: OrderTopic :execrows
update discovery_topics set position=sqlc.arg(position)::int where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid;

-- name: Leads :many
select l.id::text as id, l.topic_id::text as topic_id, coalesce(l.parent_id::text,'')::text as parent_id, l.kind, l.title, l.note, l.suggested_by, l.state,
 l.waiting_since, l.rev, m.display_name as name, l.changed as at
from discovery_leads l join members m on m.tenant_id=l.tenant_id and m.id=l.editor_id
where l.discovery_id=sqlc.arg(discovery_id)::uuid order by l.added, l.id;

-- name: LeadTopic :one
select topic_id::text from discovery_leads where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid;

-- name: InsertLead :exec
insert into discovery_leads(discovery_id,id,topic_id,parent_id,kind,title,note,suggested_by,state,waiting_since,editor_id)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(id)::uuid,sqlc.arg(topic_id)::uuid,nullif(sqlc.arg(parent_id)::text,'')::uuid,sqlc.arg(kind),
 sqlc.arg(title),sqlc.arg(note),sqlc.arg(suggested_by),sqlc.arg(state),case when sqlc.arg(state)='waiting' then now() end,app_member());

-- name: UpdateLead :execrows
update discovery_leads set topic_id=sqlc.arg(topic_id)::uuid,kind=sqlc.arg(kind),title=sqlc.arg(title),note=sqlc.arg(note),
 suggested_by=sqlc.arg(suggested_by),state=sqlc.arg(state),
 waiting_since=case when sqlc.arg(state)='waiting' then coalesce(waiting_since,now()) end,editor_id=app_member(),rev=rev+1,changed=now()
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int;

-- name: DeleteLead :execrows
delete from discovery_leads where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int;

-- name: Materials :many
select source_id::text as source_id, coalesce(topic_id::text,'')::text as topic_id, coalesce(meeting_id::text,'')::text as meeting_id, held_at, people, area, questions, coalesce(file_name,'')::text as file_name,
 coalesce(file_size,0)::bigint as file_size, rev
from discovery_materials where discovery_id=sqlc.arg(discovery_id)::uuid;

-- name: SaveMaterial :execrows
insert into discovery_materials(discovery_id,source_id,topic_id,held_at,people,area,questions)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(source_id)::uuid,nullif(sqlc.arg(topic_id)::text,'')::uuid,sqlc.narg(held_at)::timestamptz,sqlc.arg(people),sqlc.arg(area),sqlc.arg(questions)::jsonb)
on conflict(tenant_id,discovery_id,source_id) do update set topic_id=excluded.topic_id,held_at=excluded.held_at,people=excluded.people,
 area=excluded.area,questions=excluded.questions,rev=discovery_materials.rev+1 where discovery_materials.rev=sqlc.arg(rev)::int;

-- name: SaveMaterialFile :exec
insert into discovery_materials(discovery_id,source_id,meeting_id,held_at,file_name,file_mime,file_size,file_sha256)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(source_id)::uuid,nullif(sqlc.arg(meeting_id)::text,'')::uuid,sqlc.narg(held_at)::timestamptz,sqlc.arg(file_name)::text,sqlc.arg(file_mime)::text,sqlc.arg(file_size)::bigint,sqlc.arg(file_sha256)::bytea)
on conflict(tenant_id,discovery_id,source_id) do update set file_name=excluded.file_name,file_mime=excluded.file_mime,file_size=excluded.file_size,
 file_sha256=excluded.file_sha256,rev=discovery_materials.rev+1;

-- name: EnsureMaterial :exec
insert into discovery_materials(discovery_id,source_id) values(sqlc.arg(discovery_id)::uuid,sqlc.arg(source_id)::uuid) on conflict do nothing;

-- name: MaterialFile :one
select file_name::text as file_name, file_mime::text as file_mime, file_sha256::bytea as file_sha256
from discovery_materials where discovery_id=sqlc.arg(discovery_id)::uuid and source_id=sqlc.arg(source_id)::uuid and file_sha256 is not null;

-- name: SourceWritable :one
select (s.author_id=app_member() or (not sqlc.arg(author_only)::boolean and not s.private and s.kind in ('interview','minutes')))::boolean as writable from discovery_sources s
where s.discovery_id=sqlc.arg(discovery_id)::uuid and s.id=sqlc.arg(id)::uuid order by s.version desc limit 1;

-- name: DeleteSource :execrows
delete from discovery_sources s where s.discovery_id=sqlc.arg(discovery_id)::uuid and s.id=sqlc.arg(id)::uuid and (s.author_id=app_member() or sqlc.arg(admin)::boolean)
and sqlc.arg(version)::int=(select max(v.version) from discovery_sources v where v.discovery_id=s.discovery_id and v.id=s.id);

-- name: DeleteMaterial :exec
delete from discovery_materials where discovery_id=sqlc.arg(discovery_id)::uuid and source_id=sqlc.arg(source_id)::uuid;

-- name: SetSourcePrivate :execrows
update discovery_sources s set private=sqlc.arg(private)::boolean where s.discovery_id=sqlc.arg(discovery_id)::uuid and s.id=sqlc.arg(id)::uuid and (s.author_id=app_member() or sqlc.arg(admin)::boolean)
and sqlc.arg(version)::int=(select max(v.version) from discovery_sources v where v.discovery_id=s.discovery_id and v.id=s.id);

-- name: SearchSources :many
select s.id::text as id, (case when position(lower(sqlc.arg(query)::text) in lower(s.body))>0
 then substr(s.body,greatest(1,position(lower(sqlc.arg(query)::text) in lower(s.body))-90),240) else '' end)::text as passage
from (select distinct on(id) id,title,body,added from discovery_sources where discovery_id=sqlc.arg(discovery_id)::uuid order by id,version desc) s
left join discovery_materials m on m.discovery_id=sqlc.arg(discovery_id)::uuid and m.source_id=s.id
left join discovery_materials g on g.discovery_id=m.discovery_id and g.source_id=m.meeting_id
where position(lower(sqlc.arg(query)::text) in lower(s.title||' '||coalesce(m.people,'')||' '||coalesce(m.area,'')||' '||s.body))>0
order by coalesce(m.held_at,g.held_at,s.added) desc,s.id limit 200;
