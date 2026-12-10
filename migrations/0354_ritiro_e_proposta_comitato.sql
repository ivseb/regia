-- Verifica di usabilità, C16 e C33.
-- C16: il richiedente che non ha più il pulsante «Ritira» (dalla presa in carico in poi) chiede di chiudere la
-- richiesta; la decide chi la segue. Una sola richiesta aperta per richiesta.
create table request_closures (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  element_id uuid not null,
  requested_by uuid,
  reason text not null check (length(reason) between 1 and 2000),
  created_at timestamptz not null default now(),
  answered_by uuid,
  answered_at timestamptz,
  answer text check (answer in ('closed', 'declined')),
  answer_note text not null default '' check (length(answer_note) <= 2000),
  primary key (tenant_id, id),
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, requested_by) references members (tenant_id, id) on delete set null (requested_by),
  foreign key (tenant_id, answered_by) references members (tenant_id, id) on delete set null (answered_by)
);
create unique index request_closures_open_uq on request_closures (tenant_id, element_id) where answered_at is null;
create index request_closures_requested_by_idx on request_closures (tenant_id, requested_by) where requested_by is not null;
create index request_closures_answered_by_idx on request_closures (tenant_id, answered_by) where answered_by is not null;
select enable_tenant_rls('request_closures');

-- C33: chi segue la richiesta la propone a un organo; la mette all'ordine del giorno il segretario.
create table meeting_proposals (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  element_id uuid not null,
  body_id uuid not null,
  proposed_by uuid,
  ask text not null check (length(ask) between 1 and 2000),
  created_at timestamptz not null default now(),
  status text not null default 'open' check (status in ('open', 'added', 'declined')),
  meeting_id uuid,
  resolved_by uuid,
  resolved_at timestamptz,
  resolved_note text not null default '' check (length(resolved_note) <= 2000),
  primary key (tenant_id, id),
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, body_id) references governance_bodies (tenant_id, id) on delete cascade,
  foreign key (tenant_id, proposed_by) references members (tenant_id, id) on delete set null (proposed_by),
  foreign key (tenant_id, meeting_id) references meetings (tenant_id, id) on delete set null (meeting_id),
  foreign key (tenant_id, resolved_by) references members (tenant_id, id) on delete set null (resolved_by)
);
create unique index meeting_proposals_open_uq on meeting_proposals (tenant_id, element_id, body_id) where status = 'open';
create index meeting_proposals_body_idx on meeting_proposals (tenant_id, body_id, status);
create index meeting_proposals_proposed_by_idx on meeting_proposals (tenant_id, proposed_by) where proposed_by is not null;
create index meeting_proposals_meeting_idx on meeting_proposals (tenant_id, meeting_id) where meeting_id is not null;
create index meeting_proposals_resolved_by_idx on meeting_proposals (tenant_id, resolved_by) where resolved_by is not null;
create index meeting_proposals_element_idx on meeting_proposals (tenant_id, element_id);

-- C37: che cosa si chiede di decidere su un punto all'ordine del giorno (dalla proposta).
alter table meeting_items add column ask text;
