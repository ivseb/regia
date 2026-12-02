-- Comitati (verifica di usabilità, terza ondata: G10, G11, G12).
--
-- G10. Una seduta annullata dice perché, chi e quando: «Annulla la seduta…» chiede la motivazione.
--
-- G11. Una decisione di comitato registrata per errore si corregge. Prima dell'approvazione del verbale
-- la correzione cambia il punto dell'ordine del giorno e resta qui come storia («correction»). Dopo, la
-- seduta è immutabile (meetings_immutable, 0013): la correzione è una rettifica, un atto nuovo che
-- rimanda alla decisione corretta («rectification») senza toccare il verbale. Le righe non si modificano
-- e non si cancellano.
--
-- G12. Le condizioni di un'approvazione diventano voci: ognuna con un responsabile e una scadenza, da
-- segnare come soddisfatte. Il testo resta in approval_steps.conditions e meeting_items.conditions.

alter table meetings
  add column cancel_reason text check (cancel_reason is null or length(cancel_reason) <= 2000),
  add column cancelled_at timestamptz,
  add column cancelled_by uuid;
alter table meetings add constraint meetings_cancelled_by_fk
  foreign key (tenant_id, cancelled_by) references members (tenant_id, id) on delete set null (cancelled_by);
create index meetings_cancelled_by_idx on meetings (tenant_id, cancelled_by) where cancelled_by is not null;

create table meeting_decision_corrections (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  meeting_id uuid not null,
  element_id uuid not null,
  kind text not null check (kind in ('correction', 'rectification')),
  -- La decisione di prima (quella corretta) e quella giusta.
  from_outcome text not null,
  from_note text,
  from_conditions text,
  outcome text not null check (outcome in ('approved', 'approved_with_conditions', 'rejected', 'deferred', 'informational')),
  note text,
  conditions text,
  reason text not null check (length(btrim(reason)) between 1 and 2000),
  -- Il passo di approvazione deciso con la decisione giusta (nessuno per la presa d'atto).
  step_id uuid,
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, meeting_id) references meetings (tenant_id, id) on delete cascade,
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, step_id) references approval_steps (tenant_id, id) on delete set null (step_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create index meeting_decision_corrections_meeting_idx on meeting_decision_corrections (tenant_id, meeting_id, created_at);
create index meeting_decision_corrections_element_idx on meeting_decision_corrections (tenant_id, element_id);
create index meeting_decision_corrections_step_idx on meeting_decision_corrections (tenant_id, step_id) where step_id is not null;
create index meeting_decision_corrections_by_idx on meeting_decision_corrections (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('meeting_decision_corrections');

create or replace function meeting_decision_corrections_immutable() returns trigger language plpgsql as $$
begin
  raise exception 'le correzioni delle decisioni sono storia: non si modificano né si cancellano';
end $$;
create trigger meeting_decision_corrections_no_change before update or delete on meeting_decision_corrections
  for each row when (pg_trigger_depth() = 0)
  execute function meeting_decision_corrections_immutable();

create table approval_conditions (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  request_id uuid not null,
  step_id uuid not null,
  ordinal smallint not null,
  text text not null check (length(btrim(text)) between 1 and 1000),
  owner_id uuid,
  due_date date,
  status text not null default 'open' check (status in ('open', 'met')),
  met_at timestamptz,
  met_by uuid,
  met_note text check (met_note is null or length(met_note) <= 2000),
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, request_id) references approval_requests (tenant_id, id) on delete cascade,
  foreign key (tenant_id, step_id) references approval_steps (tenant_id, id) on delete cascade,
  foreign key (tenant_id, owner_id) references members (tenant_id, id) on delete set null (owner_id),
  foreign key (tenant_id, met_by) references members (tenant_id, id) on delete set null (met_by),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  constraint approval_conditions_met check (status = 'open' or met_at is not null)
);
create index approval_conditions_request_idx on approval_conditions (tenant_id, request_id, ordinal);
create index approval_conditions_step_idx on approval_conditions (tenant_id, step_id);
create index approval_conditions_owner_idx on approval_conditions (tenant_id, owner_id) where owner_id is not null;
create index approval_conditions_met_by_idx on approval_conditions (tenant_id, met_by) where met_by is not null;
create index approval_conditions_created_by_idx on approval_conditions (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('approval_conditions');
