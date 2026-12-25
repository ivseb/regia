-- Il calendario degli organi: chi lo gestisce, le sedute che si ripetono e l'indirizzo personale da aggiungere al
-- proprio calendario (Outlook, Google, Apple).

-- Chi crea, sposta e annulla le sedute: tutti i membri dell'organo oppure solo presidente e segretario. Ordine del
-- giorno, verbale e decisioni restano in ogni caso a presidente e segretario.
alter table governance_bodies add column calendar_by text not null default 'members'
    constraint governance_bodies_calendar_by_check check (calendar_by in ('members', 'officers'));

-- Le sedute nate insieme da una ripetizione: si spostano o si annullano una per volta o tutte.
alter table meetings add column series_id uuid;
create index meetings_series_idx on meetings (tenant_id, series_id) where series_id is not null;

-- Le finestre pubblicate finora con un solo comando sono una serie: hanno lo stesso istante di creazione.
update meetings m set series_id = s.id
from (select tenant_id, body_id, created_at, gen_random_uuid() as id from meetings where capacity is not null
      group by tenant_id, body_id, created_at having count(*) > 1) s
where m.tenant_id = s.tenant_id and m.body_id = s.body_id and m.created_at = s.created_at and m.capacity is not null;

-- L'indirizzo personale: uno per persona. Si conserva solo l'impronta, il testo si vede quando nasce.
create table calendar_feeds (
    tenant_id uuid not null references tenants (id) on delete cascade,
    member_id uuid not null,
    token_hash bytea not null unique,
    created_at timestamp with time zone not null default now(),
    last_used_at timestamp with time zone,
    primary key (tenant_id, member_id),
    foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade
);
select enable_tenant_rls('calendar_feeds');
grant select, insert, update, delete on calendar_feeds to mytrack_app;

-- Chi legge l'indirizzo non ha una sessione: l'impronta dice di quale persona è. Una persona non più attiva o con
-- l'accesso scaduto non dà più niente.
create function calendar_feed_use(p_hash bytea) returns table (tenant_id uuid, member_id uuid)
    language plpgsql security definer set search_path to 'public', 'pg_temp' as $$
begin
  update calendar_feeds f set last_used_at = now()
  where f.token_hash = p_hash and (f.last_used_at is null or f.last_used_at < now() - interval '1 minute');
  return query
    select f.tenant_id, f.member_id from calendar_feeds f
    join members m on m.tenant_id = f.tenant_id and m.id = f.member_id
    join tenants t on t.id = f.tenant_id
    where f.token_hash = p_hash and m.status = 'active' and (m.access_until is null or m.access_until > now())
      and t.status = 'active';
end $$;
revoke all on function calendar_feed_use(bytea) from public;
grant execute on function calendar_feed_use(bytea) to mytrack_app;
