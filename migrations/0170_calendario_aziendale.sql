-- Calendario aziendale (docs/sviluppo/calendario-aziendale.md).
--
-- Un'organizzazione ha un calendario predefinito (Italia, lunedì-venerdì, festività nazionali:
-- come si comportava Regia prima) e può averne altri, per sede, team o persona. Ogni calendario
-- dice quali giorni della settimana si lavora e ha dei giorni speciali (festività, santo
-- patrono, chiusure aziendali, giorni lavorati in via eccezionale), anche con ricorrenza annuale.
-- Chi non configura niente vede gli stessi conti di prima.
--
-- La RLS isola solo le organizzazioni tra loro, come per le altre tabelle.

create table work_calendars (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null,
  name text not null check (length(btrim(name)) between 1 and 100),
  -- Paese delle festività nazionali (codice a due lettere; oggi solo IT). Vuoto = nessuna.
  country text not null default 'IT' check (country = '' or country ~ '^[A-Z]{2}$'),
  national boolean not null default true,
  -- Giorni lavorativi della settimana: 1 = lunedì ... 7 = domenica.
  work_weekdays smallint[] not null default '{1,2,3,4,5}'
    check (cardinality(work_weekdays) between 1 and 7 and work_weekdays <@ array[1,2,3,4,5,6,7]::smallint[]),
  is_default boolean not null default false,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id)
);
create unique index work_calendars_name_uq on work_calendars (tenant_id, lower(name));
-- Un solo calendario predefinito per organizzazione.
create unique index work_calendars_default_uq on work_calendars (tenant_id) where is_default;
select enable_tenant_rls('work_calendars');

create table work_calendar_days (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null,
  calendar_id uuid not null,
  -- holiday = festività aggiunta, patron = santo patrono, closure = chiusura aziendale (non
  -- lavorativi); working = giorno lavorato in via eccezionale (lavorativo anche di sabato).
  kind text not null check (kind in ('holiday', 'patron', 'closure', 'working')),
  name text not null check (length(btrim(name)) between 1 and 100),
  date_from date not null,
  date_to date not null,
  -- Ogni anno: valgono il mese e il giorno di date_from e date_to.
  yearly boolean not null default false,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, calendar_id) references work_calendars (tenant_id, id) on delete cascade,
  check (date_to >= date_from and date_to - date_from < 366)
);
create index work_calendar_days_cal_idx on work_calendar_days (tenant_id, calendar_id, date_from);
select enable_tenant_rls('work_calendar_days');

-- A chi si applica un calendario: una unità organizzativa (sede; vale anche per le unità sotto),
-- un team o una persona. Un destinatario ha un solo calendario.
create table work_calendar_links (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null,
  calendar_id uuid not null,
  org_unit_id uuid,
  team_id uuid,
  member_id uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, calendar_id) references work_calendars (tenant_id, id) on delete cascade,
  foreign key (tenant_id, org_unit_id) references org_units (tenant_id, id) on delete cascade,
  foreign key (tenant_id, team_id) references teams (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade,
  check (num_nonnulls(org_unit_id, team_id, member_id) = 1)
);
create unique index work_calendar_links_org_uq on work_calendar_links (tenant_id, org_unit_id) where org_unit_id is not null;
create unique index work_calendar_links_team_uq on work_calendar_links (tenant_id, team_id) where team_id is not null;
create unique index work_calendar_links_member_uq on work_calendar_links (tenant_id, member_id) where member_id is not null;
create index work_calendar_links_cal_idx on work_calendar_links (tenant_id, calendar_id);
select enable_tenant_rls('work_calendar_links');

-- Un calendario predefinito per ogni organizzazione già esistente (le nuove lo ricevono dal
-- provisioning). L'inserimento passa dal proprietario dello schema: la RLS non lo ferma.
insert into work_calendars (tenant_id, id, name, country, national, work_weekdays, is_default)
select t.id, gen_random_uuid(), 'Calendario aziendale', 'IT', true, '{1,2,3,4,5}', true from tenants t;

-- Nuova area dei responsabili della configurazione: l'organizzazione (calendari).
alter table config_owners drop constraint config_owners_area_check;
alter table config_owners add constraint config_owners_area_check
  check (area in ('processes', 'reviews', 'requirements', 'devsecops', 'approvals', 'portal', 'governance', 'organization'));
