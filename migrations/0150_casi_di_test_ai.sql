-- Casi di test proposti dall'AI per una story (funzione «casi_test», docs/test-management.md e
-- docs/sviluppo/ai.md «Casi di test dalla story»).
--
-- Il modello propone fino a sei casi; la persona sceglie quali creare, anche cambiandoli, e
-- scarta gli altri. Le proposte restano finché non si decide (riaprendo la scheda non si rifà la
-- chiamata) e le vede solo chi le ha chieste: vengono da dati letti con i suoi permessi. Una nuova
-- richiesta per la stessa story supera quelle ancora aperte. Lo stato serve anche alla resa
-- delle proposte nella pagina del consumo dell'AI.

create table test_case_ai_proposals (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  story_id uuid not null,
  position integer not null default 0,
  title text not null check (length(title) between 1 and 500),
  preconditions text not null default '' check (length(preconditions) <= 4000),
  -- [{action, expected, data}], come ext_test_case.steps.
  steps jsonb not null default '[]',
  reason text not null default '' check (length(reason) <= 1000),
  confidence text not null check (confidence in ('alta','media','bassa')),
  -- accepted: creato com'era; edited: creato dopo averlo cambiato; failed: accettato ma non creato.
  status text not null default 'proposed' check (status in ('proposed','accepted','edited','discarded','superseded','failed')),
  -- Il caso creato. Niente chiave esterna: la storia della proposta resta anche se il caso sparisce.
  case_id uuid,
  error text check (error is null or length(error) <= 1000),
  created_by uuid not null,
  created_at timestamptz not null default now(),
  decided_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, story_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete cascade
);
create index on test_case_ai_proposals (tenant_id, story_id, created_by) where status = 'proposed';
create index on test_case_ai_proposals (tenant_id, created_at);
select enable_tenant_rls('test_case_ai_proposals');
