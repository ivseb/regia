-- name: InsertLookup :one
insert into discovery_lookups(discovery_id,kind,start,question,topic_id,repository,production)
values(sqlc.arg(discovery_id)::uuid,sqlc.arg(kind),sqlc.arg(start)::text[]::uuid[],sqlc.arg(question),nullif(sqlc.arg(topic_id)::text,'')::uuid,sqlc.arg(repository),sqlc.arg(production)) returning id::text;

-- name: RetryLookup :execrows
update discovery_lookups set state='asked',member_id=app_member(),error='',tries=0,lease=null,asked=now(),finished=null
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and state='failed';

-- name: DeleteLookup :execrows
delete from discovery_lookups where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and state in ('asked','failed');

-- name: DropSourceLookups :exec
delete from discovery_lookups where discovery_id=sqlc.arg(discovery_id)::uuid and source_id=sqlc.arg(source_id)::uuid;

-- name: OpenLookups :one
select count(*)::int from discovery_lookups where discovery_id=sqlc.arg(discovery_id)::uuid and state in ('asked','running');

-- name: Lookups :many
select l.id::text as id, l.kind, l.start::text[] as start, l.question, coalesce(l.topic_id::text,'')::text as topic_id, l.repository, l.production, l.state, l.looking, l.error, l.targets, l.outcome, l.result,
 coalesce(l.source_id::text,'')::text as source_id, l.cost::float8 as cost, l.asked, l.finished, m.display_name::text as name
from discovery_lookups l join members m on m.tenant_id=l.tenant_id and m.id=l.member_id
where l.discovery_id=sqlc.arg(discovery_id)::uuid order by l.asked desc limit 100;

-- name: DueLookups :many
select l.tenant_id::text as tenant_id, l.discovery_id::text as discovery_id, l.id::text as id, l.member_id::text as member_id from discovery_lookups l
join members m on m.tenant_id=l.tenant_id and m.id=l.member_id
join ai_settings a on a.tenant_id=l.tenant_id and a.enabled
where l.state='asked' and (l.lease is null or l.lease<now()) or l.state='running' and l.lease<now() order by l.asked limit 50;

-- name: ClaimLookup :one
update discovery_lookups set state='running',looking='',error='',tries=tries+1,lease=now()+interval '90 sec'
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and (state='asked' or state='running' and lease<now())
returning tries, kind, start::text[] as start, result, question, coalesce(topic_id::text,'')::text as topic_id, repository, production;

-- name: KeepLookup :exec
update discovery_lookups set lease=now()+interval '90 sec'
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and state='running';

-- name: LookupProgress :exec
update discovery_lookups set looking=sqlc.arg(looking) where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and state='running';

-- name: SaveLookupResult :exec
update discovery_lookups set result=sqlc.arg(result) where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and state='running';

-- name: FinishedReach :one
select result from discovery_lookups
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and kind='reach' and state='done' for update;

-- name: SaveReach :exec
update discovery_lookups set result=sqlc.arg(result) where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and kind='reach' and state='done';

-- name: FinishLookup :exec
update discovery_lookups set state='done',error='',looking='',lease=null,finished=now(),targets=sqlc.arg(targets),outcome=sqlc.arg(outcome),result=sqlc.arg(result),
 source_id=sqlc.arg(source_id)::uuid,cost=sqlc.arg(cost)::float8::numeric
where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and state='running';

-- name: PauseLookup :exec
-- Il servizio AI non risponde: il tentativo non conta e si riprova fra due minuti. Dopo tre giorni si chiude.
update discovery_lookups set error=sqlc.arg(error),looking='',tries=greatest(tries-1,0),
 state=case when asked<now()-interval '3 days' then 'failed' else 'asked' end,
 lease=case when asked<now()-interval '3 days' then null else now()+interval '2 min' end,
 finished=case when asked<now()-interval '3 days' then now() end
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and state='running';

-- name: FailLookup :exec
update discovery_lookups set state='failed',error=sqlc.arg(error),looking='',lease=null,finished=now(),cost=cost+sqlc.arg(cost)::float8::numeric
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and state in ('asked','running');
