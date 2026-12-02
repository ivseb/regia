-- Analisi all'invio della richiesta (docs/ai.md «Analisi all'invio», docs/sviluppo/ai.md).
--
-- Quando nasce una richiesta di business (portale del richiedente o creazione interna) e
-- l'organizzazione ha acceso l'analisi all'invio, Regia chiede in background:
--   - la categoria di rischio, fra i valori del campo a elenco «categoria_rischio» della richiesta
--     configurato dall'organizzazione (funzione «classificazione»);
--   - le applicazioni probabilmente impattate (funzione «impatti», con l'architettura accesa).
-- Sono proposte: le decide chi fa l'analisi della richiesta (scheda Analisi), mai il richiedente.
-- Un errore dell'AI non ferma l'invio: l'esito resta qui con il suo codice.

-- Interruttore dell'organizzazione: spento finché chi amministra non lo accende (costa budget a
-- ogni richiesta inviata).
alter table ai_settings add column submit_analysis boolean not null default false;

-- Le proposte di impatto fatte all'invio non sono della persona che ha inviato la richiesta (il
-- richiedente del portale non vede il catalogo): le vede e le decide chi può creare gli impatti
-- della richiesta, ognuno solo per le applicazioni che può leggere.
alter table impact_ai_proposals add column at_submit boolean not null default false;
create index on impact_ai_proposals (tenant_id, request_id) where status = 'proposed' and at_submit;

create table request_ai_intake (
  tenant_id uuid not null references tenants(id) on delete cascade,
  request_id uuid not null,
  -- running: in corso; done: finita (anche con errori, scritti negli esiti).
  state text not null default 'running' check (state in ('running','done')),
  -- Esito della categoria: ok (proposta o nessuna adatta), no_field (campo non configurato),
  -- already_set (la richiesta l'ha già), altrimenti il codice dell'errore. Nullo finché è in corso.
  risk_outcome text check (risk_outcome is null or length(risk_outcome) <= 60),
  -- Esito degli impatti: ok, off (architettura spenta), altrimenti il codice dell'errore.
  impacts_outcome text check (impacts_outcome is null or length(impacts_outcome) <= 60),
  -- Categoria proposta: chiave del campo e id dell'opzione (niente chiave esterna: l'opzione può
  -- sparire, e allora la proposta non si mostra più).
  risk_field text check (risk_field is null or length(risk_field) <= 40),
  risk_option_id text check (risk_option_id is null or length(risk_option_id) <= 200),
  risk_reason text not null default '' check (length(risk_reason) <= 1000),
  risk_status text check (risk_status in ('proposed','accepted','discarded')),
  -- Proposte di impatto salvate all'invio.
  impacts integer not null default 0,
  created_by uuid not null,
  created_at timestamptz not null default now(),
  finished_at timestamptz,
  decided_by uuid,
  decided_at timestamptz,
  primary key (tenant_id, request_id),
  check ((risk_option_id is null) = (risk_status is null)),
  foreign key (tenant_id, request_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete cascade
);
select enable_tenant_rls('request_ai_intake');
