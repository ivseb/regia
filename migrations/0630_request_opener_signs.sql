-- Chi apre una richiesta non ne è lo sponsor e non ne approva né il passaggio né il budget, anche quando li manda in
-- approvazione un altro. L'organizzazione può permetterlo (per esempio dove una persona sola chiede e decide).
alter table separation_settings add column opener_may_sign boolean not null default false;

-- Vero se chi apre una richiesta può anche approvarla: lo permette l'organizzazione, oppure c'è una sola persona attiva.
create function request_opener_may_sign() returns boolean
    language sql stable
    as $$
  select coalesce((select s.opener_may_sign from separation_settings s where s.tenant_id = app_tenant()), false)
      or (select count(*) from members m where m.tenant_id = app_tenant() and m.status = 'active') <= 1
$$;

-- Chi ha aperto la richiesta (business_request) di cui si approva il passaggio o il budget; nessuna riga per gli altri
-- elementi e per gli altri soggetti.
create function approval_request_opener(p_request uuid) returns uuid
    language sql stable
    as $$
  select e.reporter_id
  from approval_requests q
  join elements e on e.tenant_id = q.tenant_id and e.id = q.element_id
  join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
  where q.id = p_request and q.subject in ('stage_gate', 'budget')
$$;

-- Chi non decide l'approvazione per la separazione dei compiti, con il motivo: chi l'ha chiesta e chi ha aperto la
-- richiesta. Se l'organizzazione permette a chi apre di approvare, chi ha aperto decide anche ciò che ha inviato lui.
create function approval_requesters_barred(p_request uuid) returns table(member_id uuid, why text)
    language sql stable
    as $$
  with rq as (
    select q.requested_by, approval_request_opener(q.id) as opener, request_opener_may_sign() as allowed
    from approval_requests q where q.id = p_request
  )
  select rq.requested_by, 'requested' from rq
  where rq.requested_by is not null and not (rq.allowed and rq.requested_by is not distinct from rq.opener)
  union all
  select rq.opener, 'opened' from rq
  where rq.opener is not null and not rq.allowed and rq.opener is distinct from rq.requested_by
$$;
