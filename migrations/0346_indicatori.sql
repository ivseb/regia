-- Ondata 5 (C15): indicatori configurabili. Un indicatore è un numeratore su un denominatore, in un
-- periodo, con un obiettivo e delle soglie. Numeratore e denominatore nominano una misura del catalogo
-- in Go (internal/modules/report/measures*.go) con i suoi parametri: nessun SQL scritto dall'utente.
-- I valori calcolati restano qui, uno per periodo e per valore di scomposizione, per l'andamento.
create table indicators (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  key text not null check (key ~ '^[a-z][a-z0-9_]{0,62}$'),
  name text not null check (length(name) between 1 and 160),
  description text not null default '' check (length(description) <= 2000),
  area text not null default '' check (length(area) <= 60),
  -- {"measure": "...", "params": {...}}; il denominatore nullo vuol dire valore assoluto.
  numerator jsonb not null,
  denominator jsonb,
  aggregate text not null check (aggregate in ('ratio','count','avg','max')),
  unit text not null check (unit in ('percent','count','days')),
  period text not null check (period in ('month','quarter','year','rolling_30','rolling_90','now')),
  target numeric,
  direction text not null default 'lower_better' check (direction in ('higher_better','lower_better')),
  warn numeric,
  alert numeric,
  -- {"field": "chiave del campo"}: scompone il numeratore per i valori di un campo.
  breakdown jsonb,
  -- Da quale regola nasce l'indicatore (testo generico: procedura, minimo di gruppo).
  source text not null default '' check (length(source) <= 300),
  enabled boolean not null default true,
  starter boolean not null default false,
  created_by uuid,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create unique index indicators_key_uq on indicators (tenant_id, key);
create index indicators_created_by_idx on indicators (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('indicators');

-- Un valore per indicatore, periodo e valore di scomposizione (nullo = il totale). Il periodo «adesso»
-- ha un valore al giorno (period_start = period_end = il giorno). Lo stato è ok, warn, alert o nodata
-- (senza dati non è mai verde); note dice perché manca il dato (misura non disponibile, parametro da
-- completare, denominatore zero).
create table indicator_values (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  indicator_id uuid not null,
  period_start date not null,
  period_end date not null,
  breakdown_value text,
  numerator numeric,
  denominator numeric,
  value numeric,
  status text not null check (status in ('ok','warn','alert','nodata')),
  note text not null default '',
  detail jsonb not null default '{}',
  computed_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, indicator_id) references indicators (tenant_id, id) on delete cascade
);
create unique index indicator_values_uq on indicator_values (tenant_id, indicator_id, period_start, (coalesce(breakdown_value, '')));
select enable_tenant_rls('indicator_values');
