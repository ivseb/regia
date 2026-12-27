-- Una richiesta e il suo progetto sono lo stesso lavoro anche per i soldi: il budget si approva sulla richiesta e le
-- fatture arrivano sul progetto. finance_work dà tutti gli elementi dello stesso lavoro partendo da uno qualunque: più
-- richieste possono confluire in un progetto, quindi il legame si segue nei due versi. I progetti aggiuntivi di una
-- richiesta (carries_request_scope falso) hanno conti propri e sono lavori a parte.
create function finance_work(p uuid) returns table(id uuid)
    language sql stable
    as $$
  with recursive work(id) as (
    select p
    union
    select case when l.project_id = w.id then l.request_id else l.project_id end
    from work w join project_requests l on l.carries_request_scope and (l.project_id = w.id or l.request_id = w.id)
  )
  select id from work
$$;
