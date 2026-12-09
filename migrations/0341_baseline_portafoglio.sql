-- Ondata 5 (C11): la baseline del portafoglio, la fotografia del censimento alla chiusura della campagna.
-- Testata e righe sono immutabili: una nuova baseline è una testata nuova, la vecchia resta.
create table portfolio_baselines (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  campaign_id uuid not null,
  fiscal_year_id uuid not null,
  taken_at timestamptz not null default now(),
  taken_by uuid,
  envelope_cents bigint,
  total_cents bigint not null default 0,
  inside_cents bigint not null default 0,
  note text not null default '' check (length(note) <= 2000),
  primary key (tenant_id, id),
  foreign key (tenant_id, campaign_id) references demand_campaigns (tenant_id, id) on delete cascade,
  foreign key (tenant_id, fiscal_year_id) references fiscal_years (tenant_id, id) on delete restrict,
  foreign key (tenant_id, taken_by) references members (tenant_id, id) on delete set null (taken_by)
);
create index portfolio_baselines_campaign_idx on portfolio_baselines (tenant_id, campaign_id, taken_at desc);
create index portfolio_baselines_fy_idx on portfolio_baselines (tenant_id, fiscal_year_id);
create index portfolio_baselines_by_idx on portfolio_baselines (tenant_id, taken_by) where taken_by is not null;
select enable_tenant_rls('portfolio_baselines');

create table portfolio_baseline_items (
  tenant_id uuid not null references tenants(id) on delete cascade,
  baseline_id uuid not null,
  element_id uuid not null,
  rank integer not null,
  ref text not null default '',
  title text not null default '',
  group_value text,
  subgroup_value text,
  score numeric,
  amount_cents bigint not null default 0,
  amount_source text not null check (amount_source in ('approved_budget','estimate_high','none')),
  inside boolean not null,
  state text not null default '',
  primary key (tenant_id, baseline_id, element_id),
  foreign key (tenant_id, baseline_id) references portfolio_baselines (tenant_id, id) on delete cascade,
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade
);
create index portfolio_baseline_items_element_idx on portfolio_baseline_items (tenant_id, element_id);
select enable_tenant_rls('portfolio_baseline_items');

create or replace function portfolio_baseline_immutable() returns trigger language plpgsql as $$
begin
  raise exception 'la baseline del portafoglio è immutabile: per fotografare di nuovo si scrive una baseline nuova';
end $$;
create trigger portfolio_baselines_immutable before update on portfolio_baselines
  for each row execute function portfolio_baseline_immutable();
create trigger portfolio_baseline_items_immutable before update on portfolio_baseline_items
  for each row execute function portfolio_baseline_immutable();

alter table demand_campaigns add constraint demand_campaigns_baseline_fk foreign key (tenant_id, baseline_id)
  references portfolio_baselines (tenant_id, id) on delete set null (baseline_id);
create index demand_campaigns_baseline_idx on demand_campaigns (tenant_id, baseline_id) where baseline_id is not null;
