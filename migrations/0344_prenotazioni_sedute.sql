-- Ondata 5, agente B: le prenotazioni di una finestra (C10). Prenotare crea il punto all'ordine del giorno
-- (purpose «decisione»); dopo l'incontro l'organo promette entro quando darà l'esito, poi lo consegna.
create table meeting_bookings (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  meeting_id uuid not null,
  element_id uuid not null,
  booked_by uuid,
  booked_at timestamptz not null default now(),
  note text not null default '' check (length(note) <= 2000),
  -- Allegati dell'elemento scelti per la seduta.
  attachment_ids uuid[] not null default '{}',
  status text not null default 'booked' check (status in ('booked', 'cancelled', 'held')),
  cancelled_at timestamptz,
  cancelled_by uuid,
  cancel_reason text,
  -- Data promessa per l'esito.
  promised_at date,
  promised_by uuid,
  promised_on timestamptz,
  promise_note text not null default '' check (length(promise_note) <= 2000),
  -- Esito consegnato.
  delivered_at timestamptz,
  delivered_by uuid,
  outcome_note text not null default '' check (length(outcome_note) <= 4000),
  outcome_page_id uuid,
  primary key (tenant_id, id),
  unique (tenant_id, meeting_id, element_id),
  foreign key (tenant_id, meeting_id) references meetings (tenant_id, id) on delete cascade,
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, booked_by) references members (tenant_id, id) on delete set null (booked_by),
  foreign key (tenant_id, cancelled_by) references members (tenant_id, id) on delete set null (cancelled_by),
  foreign key (tenant_id, promised_by) references members (tenant_id, id) on delete set null (promised_by),
  foreign key (tenant_id, delivered_by) references members (tenant_id, id) on delete set null (delivered_by),
  foreign key (tenant_id, outcome_page_id) references elements (tenant_id, id) on delete set null (outcome_page_id)
);
create index meeting_bookings_element_idx on meeting_bookings (tenant_id, element_id);
create index meeting_bookings_booked_by_idx on meeting_bookings (tenant_id, booked_by) where booked_by is not null;
create index meeting_bookings_cancelled_by_idx on meeting_bookings (tenant_id, cancelled_by) where cancelled_by is not null;
create index meeting_bookings_promised_by_idx on meeting_bookings (tenant_id, promised_by) where promised_by is not null;
create index meeting_bookings_delivered_by_idx on meeting_bookings (tenant_id, delivered_by) where delivered_by is not null;
create index meeting_bookings_outcome_page_idx on meeting_bookings (tenant_id, outcome_page_id) where outcome_page_id is not null;
create index meeting_bookings_due_idx on meeting_bookings (tenant_id, promised_at) where promised_at is not null and delivered_at is null and status <> 'cancelled';
select enable_tenant_rls('meeting_bookings');
