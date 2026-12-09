-- Ondata 5 (C11): i solleciti a tempo delle scadenze della campagna. Una riga per scadenza e per anticipo
-- (7 o 1 giorni): l'inserimento con conflitto rende l'invio idempotente anche con due server.
create table demand_campaign_reminders (
  tenant_id uuid not null references tenants(id) on delete cascade,
  deadline_id uuid not null,
  days_before integer not null check (days_before in (1, 7)),
  sent_at timestamptz not null default now(),
  recipients integer not null default 0,
  primary key (tenant_id, deadline_id, days_before),
  foreign key (tenant_id, deadline_id) references demand_campaign_deadlines (tenant_id, id) on delete cascade
);
select enable_tenant_rls('demand_campaign_reminders');
