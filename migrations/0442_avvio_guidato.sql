-- Il questionario è una bozza per organizzazione. Non sostituisce le impostazioni.
create table avvio_guida (
 tenant_id uuid primary key references tenants(id) on delete cascade,
 revision integer not null default 1,
 plan jsonb not null,
 updated_at timestamptz not null default now()
);
select enable_tenant_rls('avvio_guida');

-- L'incarico segue il ciclo di vita della delega esistente.
create table avvio_incarichi (
 tenant_id uuid not null references tenants(id) on delete cascade,
 owner_id uuid not null,
 revision integer not null default 1,
 state text not null default 'open' check (state in ('open','review','done')),
 changed_by uuid,
 changed_at timestamptz not null default now(),
 primary key (tenant_id,owner_id),
 foreign key(tenant_id,owner_id) references config_owners(tenant_id,id) on delete cascade,
 foreign key(tenant_id,changed_by) references members(tenant_id,id) on delete set null (changed_by)
);
create index on avvio_incarichi(tenant_id,changed_by);
select enable_tenant_rls('avvio_incarichi');
