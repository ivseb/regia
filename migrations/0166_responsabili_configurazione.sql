-- Responsabili della configurazione (configurazione delegata, terza ondata;
-- docs/sviluppo/responsabili-configurazione.md).
--
-- Ogni riga dice chi può configurare una parte di Regia senza essere amministratore:
-- un'area intera (kind e key vuoti: per esempio «tutti i processi») oppure un oggetto
-- preciso (kind e key: per esempio il processo con chiave «acquisti»). Il titolare è
-- un gruppo (valgono i suoi membri, anche dei sottogruppi se l'opzione è attiva) oppure
-- una persona. I permessi d'area (process.admin, requirements.admin...) restano validi
-- su tutto, come prima: questa tabella aggiunge, non toglie.
--
-- La RLS isola solo le organizzazioni tra loro, come per le altre tabelle.

create table config_owners (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null,
  -- Area: processes, reviews, requirements, devsecops, approvals, portal, governance.
  area text not null check (area in ('processes', 'reviews', 'requirements', 'devsecops', 'approvals', 'portal', 'governance')),
  -- Tipo di oggetto: process, review_template, review_type, requirements_catalog,
  -- approval_policy, portal_entry, governance_body. Vuoto = tutta l'area.
  kind text not null default '' check (kind in ('', 'process', 'review_template', 'review_type', 'requirements_catalog', 'approval_policy', 'portal_entry', 'governance_body')),
  key text not null default '' check (length(key) <= 200),
  group_id uuid,
  member_id uuid,
  note text check (note is null or length(note) <= 500),
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, group_id) references groups (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  -- Titolare: un gruppo oppure una persona, mai entrambi.
  check ((group_id is null) <> (member_id is null)),
  -- Area intera (kind e key vuoti) oppure oggetto (entrambi pieni).
  check ((kind = '') = (key = ''))
);
-- Un titolare compare una sola volta per area e oggetto.
create unique index config_owners_group_uq on config_owners (tenant_id, area, kind, key, group_id) where group_id is not null;
create unique index config_owners_member_uq on config_owners (tenant_id, area, kind, key, member_id) where member_id is not null;
create index config_owners_lookup_idx on config_owners (tenant_id, area, kind, key);
create index config_owners_group_idx on config_owners (tenant_id, group_id) where group_id is not null;
create index config_owners_member_idx on config_owners (tenant_id, member_id) where member_id is not null;
create index config_owners_created_by_idx on config_owners (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('config_owners');
