-- Blocchi per fase dei campi (verifica di usabilità, «alcune cose non si cambiano dopo certi momenti»).
--
-- Ogni campo ha un «modificabile fino a» (una fase del percorso principale), accanto all'«obbligatorio
-- da»: dopo quella fase il campo è bloccato e si cambia solo riportando l'elemento indietro con
-- «Correggi la fase». Vale per tutti, anche per l'amministratore.
--
--   - campi personalizzati: type_fields.editable_until (vuoto = sempre modificabile);
--   - dati dei moduli (stima, obbligo normativo, driver… della richiesta): type_data_locks, una riga per
--     dato bloccato. I dati bloccabili e i loro predefiniti li registra il modulo nel codice.
--
-- type_lock_settings dice come valgono i predefiniti per un tipo: senza riga (organizzazioni nuove)
-- valgono quelli del modulo; «proposed» = non imposti, proposti a chi amministra il processo;
-- «dismissed» = proposta scartata; «configured» = valgono solo le righe di type_data_locks.

alter table type_fields add column editable_until text not null default ''
  check (length(editable_until) <= 100);

create table type_data_locks (
  tenant_id uuid not null references tenants(id) on delete cascade,
  type_id uuid not null,
  data_key text not null check (data_key ~ '^[a-z][a-z0-9_]{0,59}$'),
  editable_until text not null check (length(btrim(editable_until)) between 1 and 100),
  updated_at timestamptz not null default now(),
  updated_by uuid,
  primary key (tenant_id, type_id, data_key),
  foreign key (tenant_id, type_id) references element_types (tenant_id, id) on delete cascade,
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
create index type_data_locks_by_idx on type_data_locks (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('type_data_locks');

create table type_lock_settings (
  tenant_id uuid not null references tenants(id) on delete cascade,
  type_id uuid not null,
  mode text not null check (mode in ('proposed', 'dismissed', 'configured')),
  decided_at timestamptz,
  decided_by uuid,
  primary key (tenant_id, type_id),
  foreign key (tenant_id, type_id) references element_types (tenant_id, id) on delete cascade,
  foreign key (tenant_id, decided_by) references members (tenant_id, id) on delete set null (decided_by)
);
create index type_lock_settings_by_idx on type_lock_settings (tenant_id, decided_by) where decided_by is not null;
select enable_tenant_rls('type_lock_settings');

-- Organizzazioni esistenti: nessun blocco imposto. I predefiniti della richiesta arrivano come proposta.
insert into type_lock_settings (tenant_id, type_id, mode)
select tenant_id, id, 'proposed' from element_types where key = 'business_request'
on conflict do nothing;
