-- Rilasci pianificati, elementi collegati a mano e ruolo «Release manager» (verifica per compiti,
-- tema «Rilasci»; docs/rilasci.md).
--
-- Prima un rilascio nasceva solo dalla pipeline (POST /api/v1/devsecops/releases) e gli elementi
-- entravano solo se lo sviluppatore scriveva la chiave nel messaggio di commit. Ora il release
-- manager pianifica un rilascio dall'interfaccia (versione, applicazione o spazio, change o
-- richiesta, data prevista) e gli collega a mano gli elementi; quando la pipeline dichiara la
-- stessa versione, il rilascio si aggancia a quello pianificato (devsecops/plans.go).

-- Chi ha inviato il rilascio a Regia: il membro del token della pipeline (vuoto per i rilasci
-- ricevuti prima di questa migrazione).
alter table releases add column received_by uuid;
alter table releases add constraint releases_received_by_fk
  foreign key (tenant_id, received_by) references members (tenant_id, id) on delete set null (received_by);
create index on releases (tenant_id, received_by);

-- Rilascio pianificato: stessa forma di quello della pipeline (versione, servizio o applicazione,
-- ambiente, change). release_id si riempie quando la pipeline dichiara la versione (status
-- 'released'); 'cancelled' = annullato dal release manager, con il motivo.
create table release_plans (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  version text not null check (length(version) between 1 and 200),
  application_id uuid,
  space_id uuid,
  service_id uuid,
  environment text check (environment is null or length(environment) between 1 and 60),
  change_id uuid,
  planned_for date,
  note text not null default '' check (length(note) <= 2000),
  status text not null default 'planned' check (status in ('planned', 'released', 'cancelled')),
  release_id uuid,
  attached_at timestamptz,
  created_by uuid,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  cancelled_by uuid,
  cancelled_at timestamptz,
  cancel_reason text,
  primary key (tenant_id, id),
  check (application_id is not null or space_id is not null),
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete set null (application_id),
  foreign key (tenant_id, space_id) references spaces (tenant_id, id) on delete set null (space_id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete set null (service_id),
  foreign key (tenant_id, change_id) references changes (tenant_id, id) on delete set null (change_id),
  foreign key (tenant_id, release_id) references releases (tenant_id, id) on delete set null (release_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, cancelled_by) references members (tenant_id, id) on delete set null (cancelled_by)
);
create index on release_plans (tenant_id, status, planned_for);
create index on release_plans (tenant_id, application_id);
create index on release_plans (tenant_id, space_id);
create index on release_plans (tenant_id, service_id);
create index on release_plans (tenant_id, change_id);
create unique index release_plans_release_uq on release_plans (tenant_id, release_id) where release_id is not null;
create index on release_plans (tenant_id, created_by);
create index on release_plans (tenant_id, cancelled_by);
select enable_tenant_rls('release_plans');

-- Elementi collegati a mano a un rilascio (della pipeline o pianificato), con il motivo. Togliere
-- non cancella la riga: restano chi l'ha tolto, quando e perché (oltre al registro di audit).
create table release_manual_items (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  release_id uuid,
  plan_id uuid,
  element_id uuid not null,
  reason text not null check (length(reason) between 1 and 1000),
  added_by uuid,
  added_at timestamptz not null default now(),
  removed_by uuid,
  removed_at timestamptz,
  removed_reason text,
  primary key (tenant_id, id),
  check (num_nonnulls(release_id, plan_id) = 1),
  foreign key (tenant_id, release_id) references releases (tenant_id, id) on delete cascade,
  foreign key (tenant_id, plan_id) references release_plans (tenant_id, id) on delete cascade,
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, added_by) references members (tenant_id, id) on delete set null (added_by),
  foreign key (tenant_id, removed_by) references members (tenant_id, id) on delete set null (removed_by)
);
create unique index release_manual_items_uq on release_manual_items (tenant_id, coalesce(release_id, plan_id), element_id) where removed_at is null;
create index on release_manual_items (tenant_id, release_id);
create index on release_manual_items (tenant_id, plan_id);
create index on release_manual_items (tenant_id, element_id);
create index on release_manual_items (tenant_id, added_by);
create index on release_manual_items (tenant_id, removed_by);
select enable_tenant_rls('release_manual_items');

-- Ruolo di sistema «Release manager» nei tenant esistenti (i nuovi lo ricevono dal provisioning,
-- rbac/rilasci.go): pianifica i rilasci, collega gli elementi e genera la certificazione, senza
-- i permessi delle macchine (devsecops.write, devsecops.gate). Il nome è lo stesso in italiano e
-- in inglese. Un tenant che ha già un ruolo con questo nome lo tiene (nessun ruolo nuovo).
insert into roles (tenant_id, id, key, name, permissions)
select t.id, gen_random_uuid(), 'release_manager', 'Release manager', array['element.read', 'comment.write', 'release.manage']
from tenants t
on conflict do nothing;
