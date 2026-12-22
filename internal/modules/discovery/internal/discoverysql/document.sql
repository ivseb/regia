-- name: TopicExists :one
select exists(select from discovery_topics where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid);

-- name: KeepTopicVersion :exec
insert into discovery_topic_versions(discovery_id,topic_id,version,title,known,editor_id,at)
select discovery_id,id,rev,title,known,editor_id,changed from discovery_topics
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int
 and (title,known) is distinct from (sqlc.arg(title)::text,sqlc.arg(known)::text);

-- name: TopicVersions :many
select v.version, v.title, v.known, m.display_name as name, v.at
from discovery_topic_versions v join members m on m.tenant_id=v.tenant_id and m.id=v.editor_id
where v.discovery_id=sqlc.arg(discovery_id)::uuid and v.topic_id=sqlc.arg(topic_id)::uuid order by v.version desc limit 50;

-- name: Decisions :many
select d.id::text as id, d.topic_id::text as topic_id, d.question, d.options, d.chosen, coalesce(w.display_name,'')::text as decided_by, d.decided_at,
 d.rev, m.display_name as name, d.changed as at
from discovery_decisions d join members m on m.tenant_id=d.tenant_id and m.id=d.editor_id
left join members w on w.tenant_id=d.tenant_id and w.id=d.decider_id
where d.discovery_id=sqlc.arg(discovery_id)::uuid order by d.added, d.id;

-- name: InsertDecision :exec
insert into discovery_decisions(discovery_id,id,topic_id,question,options,editor_id)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(id)::uuid,sqlc.arg(topic_id)::uuid,sqlc.arg(question),sqlc.arg(options)::jsonb,app_member());

-- name: UpdateDecision :execrows
update discovery_decisions set question=sqlc.arg(question),options=sqlc.arg(options)::jsonb,chosen=sqlc.narg(chosen)::int,
 decider_id=case when sqlc.narg(chosen)::int is null then null when chosen=sqlc.narg(chosen)::int then decider_id else app_member() end,
 decided_at=case when sqlc.narg(chosen)::int is null then null when chosen=sqlc.narg(chosen)::int then decided_at else now() end,
 editor_id=app_member(),rev=rev+1,changed=now()
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and topic_id=sqlc.arg(topic_id)::uuid and rev=sqlc.arg(rev)::int;

-- name: DeleteDecision :one
delete from discovery_decisions where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int
returning topic_id::text;

-- name: SyncTopicState :exec
update discovery_topics t set state=case when o.pending then 'undecided' when sqlc.arg(settled)::boolean then 'clear' else 'open' end
from (select exists(select from discovery_decisions where discovery_id=sqlc.arg(discovery_id)::uuid and topic_id=sqlc.arg(topic_id)::uuid and chosen is null) as pending) o
where t.discovery_id=sqlc.arg(discovery_id)::uuid and t.id=sqlc.arg(topic_id)::uuid and (o.pending or t.state='undecided');

-- name: Needs :many
select n.id::text as id, n.topic_id::text as topic_id, n.text, n.note, n.rev, m.display_name as name, n.changed as at
from discovery_needs n join members m on m.tenant_id=n.tenant_id and m.id=n.editor_id
where n.discovery_id=sqlc.arg(discovery_id)::uuid order by n.added, n.id;

-- name: InsertNeed :exec
insert into discovery_needs(discovery_id,id,topic_id,text,note,editor_id)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(id)::uuid,sqlc.arg(topic_id)::uuid,sqlc.arg(text),sqlc.arg(note),app_member());

-- name: UpdateNeed :execrows
update discovery_needs set topic_id=sqlc.arg(topic_id)::uuid,text=sqlc.arg(text),note=sqlc.arg(note),editor_id=app_member(),rev=rev+1,changed=now()
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int;

-- name: DeleteNeed :execrows
delete from discovery_needs where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int;
