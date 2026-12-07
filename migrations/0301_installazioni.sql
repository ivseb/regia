-- Le installazioni: un servizio in un ambiente.
--
-- Finora «dove gira» era solo l'ultimo deploy riuscito: non si poteva dire a quale indirizzo risponde, se è
-- esposto su Internet, né che in un ambiente non gira più. L'installazione è quel fatto; il deploy è l'evento
-- che ne cambia la versione, e porta il change e l'approvazione che l'hanno autorizzato.

-- ---------------------------------------------------------------------
-- 1. Installazioni
-- ---------------------------------------------------------------------
create table installations (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  service_id uuid not null,
  environment_id uuid not null,
  url text check (length(url) <= 2000),
  -- '' = non detto
  exposure text not null default '' check (exposure in ('', 'internal', 'internet')),
  note text not null default '' check (length(note) <= 2000),
  -- Dismessa: qui non gira più. I deploy fino a quel momento non contano; uno successivo la riattiva.
  retired_at timestamptz,
  retired_by uuid,
  retired_note text not null default '' check (length(retired_note) <= 2000),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade,
  foreign key (tenant_id, environment_id) references environments (tenant_id, id) on delete restrict,
  foreign key (tenant_id, retired_by) references members (tenant_id, id) on delete set null (retired_by)
);
create unique index installations_uq on installations (tenant_id, service_id, environment_id);
create index on installations (tenant_id, environment_id);
create index on installations (tenant_id, retired_by);
select enable_tenant_rls('installations');

insert into installations (tenant_id, service_id, environment_id, created_at)
select d.tenant_id, d.service_id, d.environment_id, min(d.started_at) from deployments d
where d.service_id is not null and d.status in ('succeeded', 'running')
group by 1, 2, 3;

-- ---------------------------------------------------------------------
-- 2. Il change e l'approvazione sul deploy
-- ---------------------------------------------------------------------
-- Autorizzano l'arrivo in un ambiente, non l'esistenza della versione. Quelli del rilascio restano dove sono
-- (le pipeline che li inviano lì non cambiano) e passano al deploy che il rilascio crea.
alter table deployments
  add column change_id uuid,
  add column requested_by text,
  add column approved_by text,
  add column approved_at timestamptz;
alter table deployments add constraint deployments_change_fk
  foreign key (tenant_id, change_id) references changes (tenant_id, id) on delete set null (change_id);
create index on deployments (tenant_id, change_id);

update deployments d set change_id = r.change_id, requested_by = r.requested_by, approved_by = r.approved_by, approved_at = r.approved_at
from releases r where r.tenant_id = d.tenant_id and r.id = d.release_id
  and (r.change_id is not null or r.requested_by is not null or r.approved_by is not null or r.approved_at is not null);

-- ---------------------------------------------------------------------
-- 3. Viste (con i permessi di chi legge)
-- ---------------------------------------------------------------------
-- I deploy che contano per dire che cosa gira: non quelli superati da una dismissione.
create view deployments_live with (security_invoker = true) as
  select d.tenant_id, d.id, d.service_id, d.application_element_id, d.environment_id, d.version, d.status, d.started_at, d.release_id,
         d.digest, d.source, d.change_id
  from deployments d
  where not exists (select 1 from installations i where i.tenant_id = d.tenant_id and i.service_id = d.service_id
                    and i.environment_id = d.environment_id and i.retired_at >= d.started_at);
grant select on deployments_live to mytrack_app;

-- I change di un rilascio: il suo e quelli dei deploy della stessa versione.
create view release_changes with (security_invoker = true) as
  select r.tenant_id, r.id as release_id, r.change_id from releases r where r.change_id is not null
  union
  select r.tenant_id, r.id, d.change_id from deployments d
  join releases r on r.tenant_id = d.tenant_id and r.service_id = d.service_id and lower(r.version) = lower(d.version)
   and (r.environment_id is null or r.environment_id = d.environment_id)
  where d.change_id is not null;
grant select on release_changes to mytrack_app;

-- Le approvazioni di un rilascio. environment_id nullo: approvata la versione, non un arrivo.
create view release_approvals with (security_invoker = true) as
  select r.tenant_id, r.id as release_id, r.environment_id, r.approved_by, r.approved_at from releases r where r.approved_at is not null
  union
  select r.tenant_id, r.id, d.environment_id, d.approved_by, d.approved_at from deployments d
  join releases r on r.tenant_id = d.tenant_id and r.service_id = d.service_id and lower(r.version) = lower(d.version)
   and (r.environment_id is null or r.environment_id = d.environment_id)
  where d.approved_at is not null;
grant select on release_approvals to mytrack_app;
