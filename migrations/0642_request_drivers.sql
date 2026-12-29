-- Le motivazioni di una richiesta («perché si fa») le sceglie l'organizzazione. Finché non le tocca la tabella resta vuota e
-- valgono le cinque di partenza. name è vuoto per una motivazione di partenza lasciata com'è: il nome lo dà il catalogo,
-- nella lingua di chi legge. Una motivazione tolta ma usata da qualche richiesta resta archiviata.
create table request_drivers (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    key text not null check (key ~ '^[a-z0-9][a-z0-9_-]{0,39}$'),
    name text check (length(name) between 1 and 60),
    ordinal integer not null default 0,
    archived boolean not null default false,
    primary key (tenant_id, key)
);
create unique index request_drivers_name on request_drivers (tenant_id, lower(name)) where not archived;
select enable_tenant_rls('request_drivers');
grant select, insert, update, delete on request_drivers to mytrack_app;
alter table ext_demand drop constraint ext_demand_driver_check;
