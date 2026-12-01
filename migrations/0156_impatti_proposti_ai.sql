-- Impatti proposti dall'AI per una richiesta (funzione «impatti», docs/ai.md e
-- docs/sviluppo/ai.md «Impatti proposti dalla richiesta»).
--
-- Il modello propone fino a otto applicazioni impattate, ognuna con il motivo, la confidenza e le
-- fonti verificate da Regia (testo, asset citati, catalogo, richieste simili, dipendenze). La
-- persona sceglie quali creare, anche cambiando il tipo di intervento, e scarta le altre. Le
-- proposte restano finché non si decide e le vede solo chi le ha chieste: vengono da dati letti
-- con i suoi permessi. Una nuova richiesta per la stessa richiesta di business supera quelle
-- ancora aperte. Lo stato serve alla resa delle proposte nella pagina del consumo dell'AI.

create table impact_ai_proposals (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  request_id uuid not null,
  application_id uuid not null,
  position integer not null default 0,
  change_kind text not null default 'change' check (change_kind in ('new','change','config','decommission','none')),
  reason text not null default '' check (length(reason) <= 1000),
  confidence text not null check (confidence in ('alta','media','bassa')),
  -- [{kind: testo|asset|catalogo|simili|dipendenze, detail}], verificate da Regia.
  sources jsonb not null default '[]',
  -- accepted: creato com'era; edited: creato con un altro tipo di intervento; failed: accettato ma non creato.
  status text not null default 'proposed' check (status in ('proposed','accepted','edited','discarded','superseded','failed')),
  -- L'impatto creato. Niente chiave esterna: la storia della proposta resta anche se l'impatto sparisce.
  impact_id uuid,
  error text check (error is null or length(error) <= 1000),
  created_by uuid not null,
  created_at timestamptz not null default now(),
  decided_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, request_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete cascade
);
create index on impact_ai_proposals (tenant_id, request_id, created_by) where status = 'proposed';
create index on impact_ai_proposals (tenant_id, created_at);
select enable_tenant_rls('impact_ai_proposals');
