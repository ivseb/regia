-- Ondata 5 (C11): la campagna di demand dell'esercizio. Il contenitore del ciclo annuale: fasi con date,
-- scadenze per gruppo (programma o stream), inviti al portale e le richieste che ne fanno parte. Il plafond non
-- si copia: si legge da fiscal_years.envelope_cents.
create table demand_campaigns (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  fiscal_year_id uuid not null,
  title text not null check (length(title) between 1 and 200),
  status text not null default 'draft' check (status in ('draft','open','closed')),
  -- Chiavi dei campi della richiesta con cui si raggruppa (per esempio il programma e lo stream); facoltative.
  group_field text check (group_field is null or group_field ~ '^[a-z][a-z0-9_]{0,62}$'),
  subgroup_field text check (subgroup_field is null or subgroup_field ~ '^[a-z][a-z0-9_]{0,62}$'),
  opened_at timestamptz,
  opened_by uuid,
  closed_at timestamptz,
  closed_by uuid,
  baseline_id uuid,
  note text not null default '' check (length(note) <= 2000),
  created_by uuid,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, fiscal_year_id) references fiscal_years (tenant_id, id) on delete restrict,
  foreign key (tenant_id, opened_by) references members (tenant_id, id) on delete set null (opened_by),
  foreign key (tenant_id, closed_by) references members (tenant_id, id) on delete set null (closed_by),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  constraint demand_campaigns_fy_uq unique (tenant_id, fiscal_year_id)
);
create index demand_campaigns_opened_by_idx on demand_campaigns (tenant_id, opened_by) where opened_by is not null;
create index demand_campaigns_closed_by_idx on demand_campaigns (tenant_id, closed_by) where closed_by is not null;
create index demand_campaigns_created_by_idx on demand_campaigns (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('demand_campaigns');

-- Le fasi: si rinominano e si spostano. La fase corrente si calcola dalle date, non si salva.
create table demand_campaign_phases (
  tenant_id uuid not null references tenants(id) on delete cascade,
  campaign_id uuid not null,
  key text not null check (key ~ '^[a-z][a-z0-9_]{0,62}$'),
  ordinal integer not null,
  label text not null check (length(label) between 1 and 120),
  starts_on date,
  ends_on date,
  primary key (tenant_id, campaign_id, key),
  foreign key (tenant_id, campaign_id) references demand_campaigns (tenant_id, id) on delete cascade,
  constraint demand_campaign_phases_range check (starts_on is null or ends_on is null or ends_on >= starts_on)
);
select enable_tenant_rls('demand_campaign_phases');

-- La scadenza di una fase per un gruppo o un sottogruppo (null = tutti).
create table demand_campaign_deadlines (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  campaign_id uuid not null,
  phase_key text not null,
  group_value text,
  subgroup_value text,
  due_on date not null,
  note text not null default '' check (length(note) <= 500),
  primary key (tenant_id, id),
  foreign key (tenant_id, campaign_id) references demand_campaigns (tenant_id, id) on delete cascade,
  foreign key (tenant_id, campaign_id, phase_key) references demand_campaign_phases (tenant_id, campaign_id, key) on delete cascade
);
create unique index demand_campaign_deadlines_uq on demand_campaign_deadlines
  (tenant_id, campaign_id, phase_key, coalesce(group_value, ''), coalesce(subgroup_value, ''));
select enable_tenant_rls('demand_campaign_deadlines');

-- Le persone invitate al portale per la campagna e il gruppo che rappresentano.
create table demand_campaign_invites (
  tenant_id uuid not null references tenants(id) on delete cascade,
  campaign_id uuid not null,
  member_id uuid not null,
  group_value text,
  invited_at timestamptz not null default now(),
  invited_by uuid,
  reminded_at timestamptz,
  primary key (tenant_id, campaign_id, member_id),
  foreign key (tenant_id, campaign_id) references demand_campaigns (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade,
  foreign key (tenant_id, invited_by) references members (tenant_id, id) on delete set null (invited_by)
);
create index demand_campaign_invites_member_idx on demand_campaign_invites (tenant_id, member_id);
create index demand_campaign_invites_by_idx on demand_campaign_invites (tenant_id, invited_by) where invited_by is not null;
select enable_tenant_rls('demand_campaign_invites');

-- La richiesta che fa parte di una campagna.
alter table ext_demand add column campaign_id uuid;
alter table ext_demand add constraint ext_demand_campaign_fk foreign key (tenant_id, campaign_id)
  references demand_campaigns (tenant_id, id) on delete set null (campaign_id);
create index ext_demand_campaign_idx on ext_demand (tenant_id, campaign_id) where campaign_id is not null;
