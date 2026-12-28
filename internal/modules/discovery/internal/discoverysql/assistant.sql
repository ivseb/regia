-- name: SourceForAssistant :one
select version, title, kind, body, private, (author_id=app_member())::boolean as mine from discovery_sources
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid order by version desc limit 1;

-- La trascrizione di un incontro ha la data dell'incontro, non quella in cui è stata caricata.
-- name: SourcesForAssistant :many
select distinct on(s.id) s.id::text as id, s.version, s.title, s.kind, s.body, s.private, s.added as at,
 coalesce(m.held_at,g.held_at) as held_at, coalesce(m.people,'')::text as people, coalesce(m.area,'')::text as area, coalesce(m.topic_id::text,'')::text as topic_id, coalesce(m.meeting_id::text,'')::text as meeting_id
from discovery_sources s left join discovery_materials m on m.discovery_id=s.discovery_id and m.source_id=s.id
left join discovery_materials g on g.discovery_id=m.discovery_id and g.source_id=m.meeting_id
where s.discovery_id=sqlc.arg(discovery_id)::uuid and s.body<>'' and (not s.private or sqlc.arg(own_notes)::boolean and s.author_id=app_member())
order by s.id, s.version desc;

-- name: AskReading :execrows
insert into discovery_readings(discovery_id,source_id,version,member_id) values(sqlc.arg(discovery_id)::uuid,sqlc.arg(source_id)::uuid,sqlc.arg(version)::int,app_member())
on conflict(tenant_id,discovery_id,source_id,version) do update set state='asked',member_id=app_member(),error='',tries=0,lease=null,asked=now(),finished=null
where discovery_readings.state in ('failed','done');

-- name: ClaimReading :execrows
insert into discovery_readings(discovery_id,source_id,version,member_id,state,tries,lease)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(source_id)::uuid,sqlc.arg(version)::int,app_member(),'running',1,now()+interval '90 sec')
on conflict(tenant_id,discovery_id,source_id,version) do update set state='running',error='',tries=discovery_readings.tries+1,lease=now()+interval '90 sec'
where discovery_readings.state='asked' or discovery_readings.state='running' and discovery_readings.lease<now();

-- name: KeepReading :exec
update discovery_readings set lease=now()+interval '90 sec'
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and source_id=sqlc.arg(source_id)::uuid and version=sqlc.arg(version)::int and state='running';

-- name: FinishReading :exec
update discovery_readings set state=sqlc.arg(state),error=sqlc.arg(error),lease=null,finished=case when sqlc.arg(state)='asked' then null else now() end
where discovery_id=sqlc.arg(discovery_id)::uuid and source_id=sqlc.arg(source_id)::uuid and version=sqlc.arg(version)::int and state='running';

-- name: PauseReading :exec
-- Il servizio AI non risponde: il tentativo non conta e si riprova fra due minuti. Dopo tre giorni si chiude.
update discovery_readings set error=sqlc.arg(error),tries=greatest(tries-1,0),
 state=case when asked<now()-interval '3 days' then 'failed' else 'asked' end,
 lease=case when asked<now()-interval '3 days' then null else now()+interval '2 min' end,
 finished=case when asked<now()-interval '3 days' then now() end
where discovery_id=sqlc.arg(discovery_id)::uuid and source_id=sqlc.arg(source_id)::uuid and version=sqlc.arg(version)::int and state='running';

-- name: AbandonReading :exec
insert into discovery_readings(tenant_id,discovery_id,source_id,version,member_id,state,error,finished)
values(sqlc.arg(tenant_id)::uuid,sqlc.arg(discovery_id)::uuid,sqlc.arg(source_id)::uuid,sqlc.arg(version)::int,sqlc.arg(member_id)::uuid,'failed',sqlc.arg(error),now())
on conflict(tenant_id,discovery_id,source_id,version) do update set state='failed',error=excluded.error,lease=null,finished=now();

-- name: DueReadings :many
select x.tenant_id::text as tenant_id, x.discovery_id::text as discovery_id, x.source_id::text as source_id, x.version, x.member_id::text as member_id, x.tries from (
 select r.tenant_id, r.discovery_id, r.source_id, r.version, r.member_id, r.tries, r.asked as since from discovery_readings r
 where r.state='asked' and (r.lease is null or r.lease<now()) or r.state='running' and r.lease<now()
 union all
 select d.tenant_id, d.id, s.id, s.version, d.reader_id, 0, s.added from discoveries d
 join lateral (select distinct on(v.id) v.id, v.version, v.private, v.added, v.body, v.kind from discovery_sources v
  where v.tenant_id=d.tenant_id and v.discovery_id=d.id order by v.id, v.version desc) s on not s.private and s.kind<>'code' and length(btrim(s.body))>=60 and s.added<now()-case when s.kind in('note','interview') then interval '2 min' else interval '0' end
 where d.reader_id is not null and not d.archived
 and not exists(select from discovery_readings r where r.tenant_id=d.tenant_id and r.discovery_id=d.id and r.source_id=s.id and r.version=s.version)) x
join members m on m.tenant_id=x.tenant_id and m.id=x.member_id and m.status='active'
join ai_settings a on a.tenant_id=x.tenant_id and a.enabled
order by x.since limit sqlc.arg(max_rows)::int;

-- name: Readings :many
select distinct on(r.source_id) r.source_id::text as source_id, r.version, r.state, r.error,
 (select count(*) from discovery_suggestions g where g.discovery_id=r.discovery_id and g.source_id=r.source_id and g.state='new')::int as pending,
 (select count(*) from discovery_suggestions g where g.discovery_id=r.discovery_id and g.source_id=r.source_id)::int as total
from discovery_readings r where r.discovery_id=sqlc.arg(discovery_id)::uuid order by r.source_id, r.version desc;

-- name: AssistantState :one
select (d.reader_id is not null)::boolean as reading, coalesce(m.display_name,'')::text as reader, d.ai_limit::float8 as spend_limit,
 coalesce((select sum(u.cost) from discovery_uses u where u.discovery_id=d.id and u.at>=date_trunc('month',now())),0)::float8 as spent
from discoveries d left join members m on m.tenant_id=d.tenant_id and m.id=d.reader_id where d.id=sqlc.arg(id)::uuid;

-- name: SetReader :exec
update discoveries set reader_id=case when sqlc.arg(reading)::boolean then app_member() end where id=sqlc.arg(id)::uuid;

-- name: SetSpendLimit :exec
update discoveries set ai_limit=sqlc.arg(spend_limit)::float8::numeric where id=sqlc.arg(id)::uuid;

-- name: AddUse :exec
insert into discovery_uses(discovery_id,member_id,kind,cost,tokens) values(sqlc.arg(discovery_id)::uuid,app_member(),sqlc.arg(kind),sqlc.arg(cost)::float8::numeric,sqlc.arg(tokens)::bigint);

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
