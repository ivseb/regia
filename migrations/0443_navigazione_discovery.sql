-- I profili riducono le voci del menu. Le autorizzazioni restano nei ruoli.
create table group_navigation (
    tenant_id uuid not null default app_tenant(),
    group_id uuid not null,
    modules text[] not null check (cardinality(modules) > 0),
    revision uuid not null default gen_random_uuid(),
    primary key(tenant_id, group_id),
    foreign key(tenant_id, group_id) references groups(tenant_id,id) on delete cascade
);
select enable_tenant_rls('group_navigation');

-- Senza una preferenza locale si usa la configurazione AI aziendale.
-- Non modificare la decisione delle organizzazioni già configurate.
alter table discovery_config alter column ai set default true;
