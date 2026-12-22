-- name: SourceForAssistant :one
select version::text as version,title,body,private from discovery_sources where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid order by version desc limit 1;

-- name: ConfirmedNotes :many
select x.kind::text as kind, x.content::jsonb as content from (
 select 'topic' as kind, jsonb_build_object('title',title,'body',known) as content, position as rank, id from discovery_topics
 where discovery_id=sqlc.arg(discovery_id)::uuid and state='clear' and known<>''
 union all
 select 'candidate', content, 1000, id from (select distinct on(id) id,content from discovery_notes where discovery_id=sqlc.arg(discovery_id)::uuid and kind='candidate' order by id,version desc) c
 where c.content->>'confirmed'='true') x order by x.rank,x.id limit 18;

-- name: CachedSummary :one
select (result->>'summary')::text from discovery_summaries where discovery_id=sqlc.arg(discovery_id)::uuid and member_id=app_member() and digest=sqlc.arg(digest) and expires>now();

-- name: DeleteExpiredSummaries :exec
delete from discovery_summaries where expires<now() and member_id=app_member();

-- name: InsertSummary :exec
insert into discovery_summaries(discovery_id,member_id,digest,result)values(sqlc.arg(discovery_id)::uuid,app_member(),sqlc.arg(digest),jsonb_build_object('summary',sqlc.arg(summary)::text)) on conflict do nothing;

-- name: GithubRepositoryIsUnique :one
select (count(*)=1)::boolean from connector_repositories r
 join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
 where i.active and i.kind='github' and lower(r.full_name)=lower(sqlc.arg(repo)::text)
 and r.missing_since is null and not r.archived;

-- name: RelatedVisions :many
select d.id::text as id, d.title, d.goal, coalesce(v.known,'')::text as vision
 from discoveries d
 left join lateral (select left(string_agg(t.title||': '||t.known,E'\n' order by t.position,t.id),8000) as known
 from discovery_topics t where t.discovery_id=d.id and t.state='clear' and t.known<>'') v on true
 cross join lateral (select count(*) score from unnest(sqlc.arg(topics)::text[]) term
 where strpos(lower(d.title||' '||d.goal||' '||coalesce(v.known,'')),term)>0) hit
 where d.id<>sqlc.arg(id)::uuid and not d.archived and hit.score>0 and discovery_visible(d.id)
 and (d.owner_id=app_member() or discovery_access_of(d.id, app_member())<>'')
 and not exists(select from (select owner_id m from discoveries where id=sqlc.arg(id)::uuid
   union select mm.id from members mm where mm.status='active' and discovery_access_of(sqlc.arg(id)::uuid, mm.id)<>'') x
  where x.m<>d.owner_id and discovery_access_of(d.id, x.m)='')
 order by hit.score desc,d.changed desc,d.id limit 4;
