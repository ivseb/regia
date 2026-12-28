-- name: SetIntent :exec
-- Ciò che scrive una persona chiude la proposta di Regia su quel testo.
update discoveries set
 title=coalesce(sqlc.narg(title)::text,title), title_by=case when sqlc.narg(title)::text is null then title_by else 'person' end,
 goal=coalesce(sqlc.narg(goal)::text,goal), goal_by=case when sqlc.narg(goal)::text is null then goal_by else 'person' end,
 naming_since=case when (sqlc.narg(title)::text is not null or title_by='person') and (sqlc.narg(goal)::text is not null or goal<>'') then null else naming_since end
where id=sqlc.arg(id)::uuid;

-- name: DueNames :many
-- Dal racconto il nome si propone subito; senza racconto si aspetta che i file caricati insieme siano arrivati.
select d.tenant_id::text as tenant_id, d.id::text as discovery_id, d.owner_id::text as member_id, d.naming_tries as tries from discoveries d
join members m on m.tenant_id=d.tenant_id and m.id=d.owner_id and m.status='active'
join ai_settings a on a.tenant_id=d.tenant_id and a.enabled
where d.naming_since>now()-interval '3 days' and not d.archived and (d.naming_lease is null or d.naming_lease<now())
 and (d.goal<>'' or (select max(s.added) from discovery_sources s where s.tenant_id=d.tenant_id and s.discovery_id=d.id and not s.private and s.body<>'')<now()-interval '15 sec')
order by d.naming_since limit 50;

-- name: ClaimName :execrows
update discoveries set naming_tries=naming_tries+1,naming_lease=now()+interval '90 sec'
where id=sqlc.arg(id)::uuid and naming_since is not null and (naming_lease is null or naming_lease<now());

-- name: KeepName :exec
update discoveries set naming_lease=now()+interval '90 sec'
where tenant_id=sqlc.arg(tenant_id)::uuid and id=sqlc.arg(id)::uuid and naming_since is not null;

-- name: ProposeIntent :execrows
-- Una persona può aver scritto mentre Regia pensava: il suo testo resta.
update discoveries set
 title=case when title_by='person' then title else sqlc.arg(title)::text end, title_by=case when title_by='person' then title_by else 'ai' end,
 goal=case when goal='' then sqlc.arg(goal)::text else goal end, goal_by=case when goal='' and sqlc.arg(goal)::text<>'' then 'ai' else goal_by end,
 naming_since=null,naming_lease=null
where id=sqlc.arg(id)::uuid and naming_since is not null;

-- name: PauseName :exec
-- Il servizio AI non risponde: il tentativo non conta e si riprova fra due minuti.
update discoveries set naming_tries=greatest(naming_tries-1,0),naming_lease=now()+interval '2 min'
where tenant_id=sqlc.arg(tenant_id)::uuid and id=sqlc.arg(id)::uuid;

-- name: GiveUpName :exec
-- Resta il nome provvisorio, che si può cambiare a mano.
update discoveries set naming_since=null,naming_lease=null where tenant_id=sqlc.arg(tenant_id)::uuid and id=sqlc.arg(id)::uuid;
