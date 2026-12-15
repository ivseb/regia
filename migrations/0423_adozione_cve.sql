-- Il perimetro di lavoro è facoltativo. Le autorizzazioni non cambiano.
create table cve_profiles (
  tenant_id uuid primary key references tenants(id) on delete cascade,
  group_id uuid,
  foreign key (tenant_id, group_id) references groups (tenant_id,id) on delete cascade
);
select enable_tenant_rls('cve_profiles');

-- Il periodo di sospensione rimane visibile anche se un modello di avvio sostituisce la configurazione.
create table cve_interruptions (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  started_at timestamptz not null default now(),
  resumed_at timestamptz,
  checked_at timestamptz,
  evidence text,
  primary key (tenant_id, id)
);
create unique index cve_single_pause on cve_interruptions(tenant_id) where resumed_at is null;
select enable_tenant_rls('cve_interruptions');

create function register_cve_interruption() returns trigger language plpgsql as $$
begin
  if tg_op = 'DELETE' then
    if old.module = 'devsecops' and not old.enabled then
      update cve_interruptions set resumed_at=now() where tenant_id=old.tenant_id and resumed_at is null;
    end if;
    return old;
  end if;
  if new.module = 'devsecops' then
    if new.enabled then
      update cve_interruptions set resumed_at=now() where tenant_id=new.tenant_id and resumed_at is null;
    else
      insert into cve_interruptions(tenant_id) values(new.tenant_id) on conflict do nothing;
    end if;
  end if;
  return new;
end $$;
create trigger cve_pause after insert or update of enabled or delete on tenant_modules
  for each row execute function register_cve_interruption();

-- Ultima prova per servizio, distinta dagli eventi reali.
create table pipeline_checks (
  tenant_id uuid not null references tenants(id) on delete cascade,
  service text not null,
  repository text not null,
  application text not null,
  environment text not null,
  version text not null,
  checked_at timestamptz not null default now(),
  primary key (tenant_id,service)
);
select enable_tenant_rls('pipeline_checks');

-- Un referente segue il censimento finché il servizio non è associato al catalogo.
alter table services add column intake_owner_id uuid,
  add foreign key (tenant_id, intake_owner_id) references members (tenant_id, id) on delete set null (intake_owner_id);
create index on services(tenant_id,intake_owner_id) where intake_owner_id is not null;
