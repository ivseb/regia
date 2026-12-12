-- Budget a tranche, a mano.
--
-- Di partenza il budget approvato di un progetto è tutto disponibile: chi coordina lo divide in quote tra le parti.
-- Con la scelta «budget a tranche» (impostazioni dei progetti) chi governa il budget sblocca gli importi quando lo
-- decide, senza legame con le fasi: le quote delle parti stanno dentro ciò che è sbloccato, non dentro tutto
-- l'approvato. Vuota = mai impostata (vale come spenta): così un modello di avvio la accende solo se nessuno ha
-- già scelto, e per chi non la accende non cambia niente.
alter table project_settings add column budget_tranches boolean;

-- Le tranche sbloccate di un progetto: un importo, una nota, chi e quando. Non si modificano né si tolgono: la
-- somma è il budget disponibile del progetto (mai oltre il budget approvato).
create table project_budget_tranches (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  project_id uuid not null,
  amount_cents bigint not null check (amount_cents > 0),
  note text not null default '',
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, project_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create index on project_budget_tranches (tenant_id, project_id, created_at);
create index on project_budget_tranches (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('project_budget_tranches');
