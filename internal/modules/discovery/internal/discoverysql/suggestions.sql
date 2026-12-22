-- name: DropPendingSuggestions :exec
delete from discovery_suggestions where discovery_id=sqlc.arg(discovery_id)::uuid and source_id=sqlc.arg(source_id)::uuid and state='new';

-- name: InsertSuggestion :exec
insert into discovery_suggestions(discovery_id,source_id,version,position,kind,lead_kind,topic_id,new_topic,text,why,quote,moment)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(source_id)::uuid,sqlc.arg(version)::int,sqlc.arg(position)::int,sqlc.arg(kind),sqlc.arg(lead_kind),
 (select t.id from discovery_topics t where t.discovery_id=sqlc.arg(discovery_id)::uuid and t.id::text=sqlc.arg(topic_id)::text),sqlc.arg(new_topic),sqlc.arg(text),sqlc.arg(why),sqlc.arg(quote),sqlc.arg(moment));

-- name: Suggestions :many
select g.id::text as id, g.source_id::text as source_id, g.version, g.kind, g.lead_kind, coalesce(g.topic_id::text,'')::text as topic_id, g.new_topic, g.text, g.why, g.quote, g.moment, g.state,
 coalesce(g.lead_id::text,'')::text as lead_id, g.rev, coalesce(m.display_name,'')::text as name
from discovery_suggestions g left join members m on m.tenant_id=g.tenant_id and m.id=g.decider_id
where g.discovery_id=sqlc.arg(discovery_id)::uuid and (sqlc.arg(source_id)::text='' or g.source_id::text=sqlc.arg(source_id)::text) and (not sqlc.arg(only_open)::boolean or g.state='new')
order by g.source_id, g.position limit 400;

-- name: LockSuggestion :one
select g.id::text as id, g.source_id::text as source_id, g.version, g.kind, g.lead_kind, coalesce(g.topic_id::text,'')::text as topic_id, g.new_topic, g.text, g.why, g.quote, g.state,
 coalesce(g.lead_id::text,'')::text as lead_id, g.rev from discovery_suggestions g
where g.discovery_id=sqlc.arg(discovery_id)::uuid and g.id=sqlc.arg(id)::uuid for update;

-- name: DecideSuggestion :execrows
update discovery_suggestions set state=sqlc.arg(state),text=sqlc.arg(text),topic_id=nullif(sqlc.arg(topic_id)::text,'')::uuid,lead_id=nullif(sqlc.arg(lead_id)::text,'')::uuid,
 decider_id=case when sqlc.arg(state)='new' then null else app_member() end,decided_at=case when sqlc.arg(state)='new' then null else now() end,rev=rev+1
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and rev=sqlc.arg(rev)::int;

-- name: SourceStillCited :one
select exists(select from discovery_suggestions where discovery_id=sqlc.arg(discovery_id)::uuid and topic_id=sqlc.arg(topic_id)::uuid and source_id=sqlc.arg(source_id)::uuid
 and state='accepted' and kind not in ('lead') and id<>sqlc.arg(id)::uuid);

-- name: TopicInUse :one
select (exists(select from discovery_leads l where l.discovery_id=sqlc.arg(discovery_id)::uuid and l.topic_id=sqlc.arg(topic_id)::uuid)
 or exists(select from discovery_materials m where m.discovery_id=sqlc.arg(discovery_id)::uuid and m.topic_id=sqlc.arg(topic_id)::uuid)
 or exists(select from discovery_decisions d where d.discovery_id=sqlc.arg(discovery_id)::uuid and d.topic_id=sqlc.arg(topic_id)::uuid)
 or exists(select from discovery_needs n where n.discovery_id=sqlc.arg(discovery_id)::uuid and n.topic_id=sqlc.arg(topic_id)::uuid))::boolean as used;

-- name: DropReadings :exec
with gone as (delete from discovery_suggestions g where g.discovery_id=sqlc.arg(discovery_id)::uuid and g.source_id=sqlc.arg(source_id)::uuid)
delete from discovery_readings r where r.discovery_id=sqlc.arg(discovery_id)::uuid and r.source_id=sqlc.arg(source_id)::uuid;
