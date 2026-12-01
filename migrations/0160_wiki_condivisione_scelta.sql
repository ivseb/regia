-- Wiki personale: condivisione con persone o gruppi scelti, oltre a «tutta l'organizzazione».
--
-- La pagina resta della persona che la possiede (l'unica che la modifica); chi la riceve la legge
-- soltanto. La separazione è nel database, come per la 0087:
--   - wiki_shares tiene una riga per persona o gruppo con cui la pagina è condivisa; owner_id è
--     il proprietario della pagina, copiato qui (e tenuto coerente dalla chiave esterna composta)
--     perché le politiche di wiki_shares non leggano wiki_pages: quelle di wiki_pages leggono
--     wiki_shares e un giro inverso farebbe ricorsione;
--   - la lettura di una pagina altrui richiede che non sia tolta, che chi legge non sia un
--     richiedente del portale e che la pagina sia condivisa con tutta l'organizzazione oppure con
--     lui, direttamente o con un gruppo di cui fa parte (appartenenza non scaduta). Chi amministra l'organizzazione non ha
--     eccezioni: le politiche guardano solo il membro della transazione.

-- La chiave esterna composta di wiki_shares punta a (pagina, proprietario).
create unique index wiki_pages_owner_uq on wiki_pages (tenant_id, id, member_id);

create table wiki_shares (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  page_id uuid not null,
  owner_id uuid not null,
  -- Con chi: una persona oppure un gruppo.
  member_id uuid,
  group_id uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  check ((member_id is null) <> (group_id is null)),
  check (member_id is null or member_id <> owner_id),
  foreign key (tenant_id, page_id, owner_id) references wiki_pages (tenant_id, id, member_id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade,
  foreign key (tenant_id, group_id) references groups (tenant_id, id) on delete cascade
);
create unique index wiki_shares_member_uq on wiki_shares (tenant_id, page_id, member_id) where member_id is not null;
create unique index wiki_shares_group_uq on wiki_shares (tenant_id, page_id, group_id) where group_id is not null;
create index on wiki_shares (tenant_id, member_id) where member_id is not null;
create index on wiki_shares (tenant_id, group_id) where group_id is not null;
select enable_tenant_rls('wiki_shares');
-- Il proprietario gestisce le condivisioni delle sue pagine; chi le riceve vede solo le righe che
-- lo riguardano (servono alla politica di lettura di wiki_pages).
create policy wiki_shares_read on wiki_shares as restrictive for select
  using (owner_id = (select app_member()) or member_id = (select app_member())
    or group_id in (select g.group_id from group_members g where g.member_id = (select app_member())
      and (g.expires_at is null or g.expires_at > now())));
create policy wiki_shares_insert on wiki_shares as restrictive for insert with check (owner_id = (select app_member()));
create policy wiki_shares_update on wiki_shares as restrictive for update
  using (owner_id = (select app_member())) with check (owner_id = (select app_member()));
create policy wiki_shares_delete on wiki_shares as restrictive for delete using (owner_id = (select app_member()));

-- Il membro della transazione può leggere le pagine condivise da altri: c'è ed è attivo, e non è
-- un richiedente del portale (security invoker: la RLS del tenant vale anche qui).
create or replace function wiki_reader() returns boolean language sql stable as $$
  select coalesce((select m.member_type <> 'requester' and m.status = 'active' from members m
    where m.id = (select app_member())), false) $$;

drop policy wiki_pages_read on wiki_pages;
create policy wiki_pages_read on wiki_pages as restrictive for select
  using (member_id = (select app_member())
    or (deleted_at is null and (select wiki_reader()) and (shared or exists (
      select 1 from wiki_shares s where s.tenant_id = wiki_pages.tenant_id and s.page_id = wiki_pages.id
        and (s.member_id = (select app_member())
          or s.group_id in (select g.group_id from group_members g where g.member_id = (select app_member())
            and (g.expires_at is null or g.expires_at > now())))))));

-- Il membro anonimizzato perde la wiki e le condivisioni ricevute.
create or replace function wiki_forget_member() returns trigger language plpgsql
security definer set search_path = public, pg_temp as $$
begin
  if new.status = 'anonymized' and old.status is distinct from 'anonymized' then
    delete from wiki_sources where tenant_id = new.tenant_id and member_id = new.id;
    delete from wiki_shares where tenant_id = new.tenant_id and member_id = new.id;
    delete from wiki_pages where tenant_id = new.tenant_id and member_id = new.id;
    delete from wiki_state where tenant_id = new.tenant_id and member_id = new.id;
  end if;
  return new;
end $$;
revoke all on function wiki_forget_member() from public;
