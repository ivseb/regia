-- name: AskPicture :execrows
insert into discovery_pictures(discovery_id,member_id) values(sqlc.arg(discovery_id)::uuid,app_member())
on conflict(tenant_id,discovery_id) do update set state='asked',member_id=app_member(),error='',tries=0,lease=null,asked=now()
where discovery_pictures.state in ('failed','done');

-- name: Picture :one
select p.state, p.error, p.built, p.sources, p.content, p.rev, m.display_name::text as name from discovery_pictures p
join members m on m.tenant_id=p.tenant_id and m.id=p.member_id where p.discovery_id=sqlc.arg(discovery_id)::uuid;

-- name: PictureState :one
select p.state, p.error, p.built, p.sources, p.rev from discovery_pictures p where p.discovery_id=sqlc.arg(discovery_id)::uuid;

-- name: PictureSources :many
-- Le versioni correnti delle fonti comuni con un testo.
select s.ref::text as ref, s.size from (select distinct on(id) id::text||':'||version::text as ref, length(btrim(body))::int as size, private from discovery_sources
 where discovery_id=sqlc.arg(discovery_id)::uuid order by id, version desc) s where not s.private and s.size>0;

-- name: PictureMarks :many
select k.item_id::text as item_id, k.mark, k.item, k.at, m.display_name::text as name from discovery_picture_marks k
join members m on m.tenant_id=k.tenant_id and m.id=k.member_id where k.discovery_id=sqlc.arg(discovery_id)::uuid order by k.at, k.item_id;

-- name: SetPictureMark :exec
insert into discovery_picture_marks(discovery_id,item_id,mark,item) values(sqlc.arg(discovery_id)::uuid,sqlc.arg(item_id)::uuid,sqlc.arg(mark),sqlc.arg(item))
on conflict(tenant_id,discovery_id,item_id) do update set mark=excluded.mark,item=excluded.item,member_id=app_member(),at=now();

-- name: ClearPictureMark :execrows
delete from discovery_picture_marks where discovery_id=sqlc.arg(discovery_id)::uuid and item_id=sqlc.arg(item_id)::uuid;

-- name: DuePictures :many
-- Un quadro si scrive quando nessuna lettura della stessa Discovery è in corso. Con la lettura automatica si riscrive
-- da solo, una volta per gruppo di testi: dopo tre minuti senza novità.
select x.tenant_id::text as tenant_id, x.discovery_id::text as discovery_id, x.member_id::text as member_id, x.tries from (
 select p.tenant_id, p.discovery_id, p.member_id, p.tries, p.asked as since from discovery_pictures p
 where p.state='asked' and (p.lease is null or p.lease<now()) or p.state='running' and p.lease<now()
 union all
 select d.tenant_id, d.id, d.reader_id, 0, s.last from discoveries d
 left join discovery_pictures p on p.tenant_id=d.tenant_id and p.discovery_id=d.id
 cross join lateral (select max(v.added) as last from (select distinct on(w.id) w.private, w.added, w.body from discovery_sources w
  where w.tenant_id=d.tenant_id and w.discovery_id=d.id order by w.id, w.version desc) v where not v.private and length(btrim(v.body))>=60) s
 where d.reader_id is not null and not d.archived and s.last<now()-interval '3 min'
 and (p.discovery_id is null or p.state in ('done','failed') and p.asked<s.last)) x
join members m on m.tenant_id=x.tenant_id and m.id=x.member_id and m.status='active'
join ai_settings a on a.tenant_id=x.tenant_id and a.enabled
where not exists(select from discovery_readings r where r.tenant_id=x.tenant_id and r.discovery_id=x.discovery_id and r.state in ('asked','running'))
order by x.since limit 50;

-- name: ClaimPicture :execrows
insert into discovery_pictures(discovery_id,member_id,state,tries,lease) values(sqlc.arg(discovery_id)::uuid,app_member(),'running',1,now()+interval '90 sec')
on conflict(tenant_id,discovery_id) do update set state='running',error='',member_id=app_member(),lease=now()+interval '90 sec',
 tries=case when discovery_pictures.state in ('done','failed') then 1 else discovery_pictures.tries+1 end,
 asked=case when discovery_pictures.state in ('done','failed') then now() else discovery_pictures.asked end
where discovery_pictures.state<>'running' or discovery_pictures.lease<now();

-- name: KeepPicture :exec
update discovery_pictures set lease=now()+interval '90 sec'
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and state='running';

-- name: FinishPicture :execrows
update discovery_pictures set state='done',error='',lease=null,built=now(),sources=sqlc.arg(sources)::text[],content=sqlc.arg(content),rev=rev+1
where discovery_id=sqlc.arg(discovery_id)::uuid and state='running';

-- name: PausePicture :exec
-- Il servizio AI non risponde: il tentativo non conta e si riprova fra due minuti. Dopo tre giorni si chiude.
update discovery_pictures set error=sqlc.arg(error),tries=greatest(tries-1,0),
 state=case when asked<now()-interval '3 days' then 'failed' else 'asked' end,
 lease=case when asked<now()-interval '3 days' then null else now()+interval '2 min' end
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and state='running';

-- name: FailPicture :exec
update discovery_pictures set state='failed',error=sqlc.arg(error),lease=null
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and state in ('asked','running');

-- name: Mentioning :many
-- Le Discovery visibili con una fonte comune che contiene una delle parole, in minuscolo.
select x.discovery_id::text as id, count(*)::int as sources from (
 select distinct on(s.discovery_id, s.id) s.discovery_id, s.private, s.title, s.body from discovery_sources s order by s.discovery_id, s.id, s.version desc) x
where not x.private and exists(select from unnest(sqlc.arg(terms)::text[]) t where position(t in lower(x.title||' '||x.body))>0)
group by x.discovery_id;
