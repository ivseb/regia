-- Ondata 3, change come elemento con processo: impostazioni dell'organizzazione. L'elenco di partenza
-- delle verifiche dopo il rilascio (una voce per riga) è modificabile; vuoto = nessuna voce all'ingresso
-- in osservazione. null = elenco non ancora preparato: lo scrive la preparazione del tipo.
create table change_settings (
  tenant_id uuid primary key references tenants(id) on delete cascade,
  verification_template text[],
  updated_at timestamptz not null default now()
);
select enable_tenant_rls('change_settings');
