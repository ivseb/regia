-- Avvisi dell'organizzazione (configurazione delegata; docs/sviluppo/avvisi-organizzazione.md).
--
-- Regole del tipo «quando una richiesta di <processo> entra in <fase>, avvisa il gruppo X». Le
-- configura il responsabile del processo (config_owners) o l'amministratore. Non c'entrano con
-- `notification_rules` della 0001, che sono le scadenze delle notifiche regolamentari degli
-- incidenti.
--
-- Una regola vale per un processo e per un evento:
--   phase_enter     la richiesta entra nella fase `stage` (obbligatoria);
--   created         la richiesta nasce nel processo (`stage` vuoto);
--   approval_opened si apre una richiesta di approvazione (`stage` = fase dell'approvazione,
--                   vuoto = qualunque).
-- I destinatari sono un elenco JSON di {kind: group|member|role|body, id | key}: l'esistenza si
-- controlla quando la regola si scrive, e un riferimento che sparisce dopo non avvisa nessuno.
-- Gli avvisi in app sono sempre obbligatori; `email` aggiunge l'email (se il server ha l'SMTP).
--
-- Si leggono con una sola query per transizione: indice su (tenant, processo, evento).

create table org_notification_rules (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  process_id uuid not null,
  event text not null check (event in ('phase_enter', 'created', 'approval_opened')),
  -- Nome della fase. Vuoto = qualunque (approval_opened) o non applicabile (created).
  stage text not null default '' check (length(stage) <= 200),
  -- Condizione facoltativa nel linguaggio dei processi (sdlc.md §10); vuota = sempre.
  when_expr text not null default '' check (length(when_expr) <= 1000),
  recipients jsonb not null default '[]' check (jsonb_typeof(recipients) = 'array' and jsonb_array_length(recipients) <= 20),
  email boolean not null default false,
  -- Testo breve che compare nell'avviso.
  message text not null default '' check (length(message) <= 300),
  enabled boolean not null default true,
  created_by uuid,
  created_at timestamptz not null default now(),
  updated_by uuid,
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, process_id) references process_definitions (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by),
  -- Entrare in una fase vuole la fase; la nascita non ne ha una.
  check (event <> 'phase_enter' or stage <> ''),
  check (event <> 'created' or stage = '')
);
-- La lettura a ogni transizione: le regole attive del processo per quell'evento.
create index org_notification_rules_lookup_idx on org_notification_rules (tenant_id, process_id, event) where enabled;
create index org_notification_rules_created_by_idx on org_notification_rules (tenant_id, created_by) where created_by is not null;
create index org_notification_rules_updated_by_idx on org_notification_rules (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('org_notification_rules');
