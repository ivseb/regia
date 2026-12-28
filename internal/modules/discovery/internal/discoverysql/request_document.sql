-- name: AskDocument :execrows
insert into discovery_documents(discovery_id,member_id) values(sqlc.arg(discovery_id)::uuid,app_member())
on conflict(tenant_id,discovery_id) do update set state='asked',member_id=app_member(),error='',tries=0,lease=null,asked=now()
where discovery_documents.state in ('failed','done');

-- name: Document :one
select d.state, d.error, d.built, d.picture_rev, d.sources, d.content, d.rev, m.display_name::text as name from discovery_documents d
join members m on m.tenant_id=d.tenant_id and m.id=d.member_id where d.discovery_id=sqlc.arg(discovery_id)::uuid;

-- name: DocumentState :one
select d.state, d.error, d.built, d.picture_rev, d.rev from discovery_documents d where d.discovery_id=sqlc.arg(discovery_id)::uuid;

-- name: DocumentEdits :many
select k.piece, k.content, k.at, m.display_name::text as name from discovery_document_edits k
join members m on m.tenant_id=k.tenant_id and m.id=k.member_id where k.discovery_id=sqlc.arg(discovery_id)::uuid order by k.at, k.piece;

-- name: SetDocumentEdit :exec
insert into discovery_document_edits(discovery_id,piece,content) values(sqlc.arg(discovery_id)::uuid,sqlc.arg(piece),sqlc.arg(content))
on conflict(tenant_id,discovery_id,piece) do update set content=excluded.content,member_id=app_member(),at=now();

-- name: ClearDocumentEdit :execrows
delete from discovery_document_edits where discovery_id=sqlc.arg(discovery_id)::uuid and piece=sqlc.arg(piece);

-- name: DueDocuments :many
-- Un documento si scrive quando il quadro della stessa Discovery è fermo: nasce da lì.
select d.tenant_id::text as tenant_id, d.discovery_id::text as discovery_id, d.member_id::text as member_id, d.tries from discovery_documents d
join members m on m.tenant_id=d.tenant_id and m.id=d.member_id and m.status='active'
join ai_settings a on a.tenant_id=d.tenant_id and a.enabled
where (d.state='asked' and (d.lease is null or d.lease<now()) or d.state='running' and d.lease<now())
and not exists(select from discovery_pictures p where p.tenant_id=d.tenant_id and p.discovery_id=d.discovery_id and p.state in ('asked','running'))
order by d.asked limit 50;

-- name: ClaimDocument :execrows
update discovery_documents set state='running',error='',tries=tries+1,lease=now()+interval '90 sec'
where discovery_id=sqlc.arg(discovery_id)::uuid and (state='asked' or state='running' and lease<now());

-- name: KeepDocument :exec
update discovery_documents set lease=now()+interval '90 sec'
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and state='running';

-- name: FinishDocument :execrows
update discovery_documents set state='done',error='',lease=null,built=now(),picture_rev=sqlc.arg(picture_rev),sources=sqlc.arg(sources)::text[],content=sqlc.arg(content),rev=rev+1
where discovery_id=sqlc.arg(discovery_id)::uuid and state='running';

-- name: PauseDocument :exec
-- Il servizio AI non risponde: il tentativo non conta e si riprova fra due minuti. Dopo tre giorni si chiude.
update discovery_documents set error=sqlc.arg(error),tries=greatest(tries-1,0),
 state=case when asked<now()-interval '3 days' then 'failed' else 'asked' end,
 lease=case when asked<now()-interval '3 days' then null else now()+interval '2 min' end
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and state='running';

-- name: FailDocument :exec
update discovery_documents set state='failed',error=sqlc.arg(error),lease=null
where tenant_id=sqlc.arg(tenant_id)::uuid and discovery_id=sqlc.arg(discovery_id)::uuid and state in ('asked','running');
