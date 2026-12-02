-- «Quattro occhi» sulle modifiche sensibili alla configurazione (configurazione delegata,
-- quarta ondata; docs/sviluppo/quattro-occhi.md).
--
-- Chi ha la delega d'area o d'oggetto prepara la modifica in bozza (una proposta); per
-- pubblicarla serve la firma di un secondo responsabile dello stesso oggetto o
-- dell'amministratore. Scelta: tabella propria e non il motore delle approvazioni
-- (approval_requests), perché gli approvatori qui sono dinamici («chiunque configura lo stesso
-- oggetto, tranne chi ha proposto») e il motore ragiona per ruoli, organi e persone fissati
-- all'apertura. La proposta conserva l'input della funzione di salvataggio di sempre (payload):
-- all'approvazione si richiama quella funzione, nessuna scrittura della configurazione è duplicata.

create table config_proposals (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null,
  -- Voce del registro delle cose sensibili (approval_policy, gate_policy, process_publish...).
  sensitive_kind text not null check (length(sensitive_kind) between 1 and 80),
  -- Area (processes, approvals, devsecops, risk, grc...) e oggetto della configurazione.
  area text not null check (length(area) between 1 and 40),
  kind text not null default '' check (length(kind) <= 80),
  key text not null default '' check (length(key) <= 200),
  title text not null check (length(title) between 1 and 300),
  -- L'input della funzione di salvataggio esistente.
  payload jsonb not null,
  -- Impronta dell'oggetto quando si è proposto: se cambia, la proposta è superata.
  base text not null,
  -- Lo stato di prima e le frasi di «Cosa cambia» ({code, params}).
  before jsonb,
  changes jsonb not null default '[]',
  status text not null default 'pending' check (status in ('pending', 'approved', 'rejected', 'withdrawn', 'superseded')),
  proposed_by uuid,
  proposed_at timestamptz not null default now(),
  decided_by uuid,
  decided_at timestamptz,
  decision_note text check (decision_note is null or length(decision_note) <= 2000),
  primary key (tenant_id, id),
  foreign key (tenant_id, proposed_by) references members (tenant_id, id) on delete set null (proposed_by),
  foreign key (tenant_id, decided_by) references members (tenant_id, id) on delete set null (decided_by)
);
-- Una sola proposta in attesa per oggetto: una nuova prende il posto della precedente.
create unique index config_proposals_pending_uq on config_proposals (tenant_id, sensitive_kind, key) where status = 'pending';
create index config_proposals_status_idx on config_proposals (tenant_id, status, proposed_at desc);
create index config_proposals_proposed_by_idx on config_proposals (tenant_id, proposed_by) where proposed_by is not null;
create index config_proposals_decided_by_idx on config_proposals (tenant_id, decided_by) where decided_by is not null;
select enable_tenant_rls('config_proposals');

-- L'elenco delle cose sensibili scelto dall'organizzazione (solo tenant.admin lo cambia).
-- Senza riga valgono le impostazioni predefinite del registro.
create table config_sensitive_settings (
  tenant_id uuid primary key references tenants(id) on delete cascade,
  kinds text[] not null default '{}',
  updated_by uuid,
  updated_at timestamptz not null default now(),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
create index config_sensitive_settings_updated_by_idx on config_sensitive_settings (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('config_sensitive_settings');
