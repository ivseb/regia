-- Modelli di piano configurabili (docs/sviluppo/progetti.md): le fasi di partenza di un progetto. I quattro modelli di
-- sempre (agile, waterfall, mixed, contract) restano modelli di sistema, nel codice; qui l'organizzazione aggiunge i
-- suoi (per esempio le fasi di un SDLC a cascata) senza che servano fasi rinominate a mano.
create table plan_templates (
  tenant_id uuid not null references tenants(id) on delete cascade,
  key text not null check (key ~ '^[a-z][a-z0-9_]{0,62}$'),
  name text not null check (length(name) between 1 and 200),
  description text not null default '' check (length(description) <= 1000),
  -- [{name, gate, build}]: nome della fase, cancello acceso, fase in cui vanno i work package nati dagli impatti.
  phases jsonb not null default '[]'::jsonb check (jsonb_typeof(phases) = 'array'),
  archived boolean not null default false,
  created_at timestamptz not null default now(),
  primary key (tenant_id, key)
);
select enable_tenant_rls('plan_templates');

-- Il modello del progetto ora e' una chiave qualunque: la validazione sta nel codice (projects/create.go), che conosce
-- i modelli di sistema e quelli dell'organizzazione.
alter table ext_project drop constraint if exists ext_project_template_check;
alter table ext_project add constraint ext_project_template_format check (template ~ '^[a-z][a-z0-9_]{0,62}$');
