-- Legami tra elementi: quando un elemento entra in una fase, un altro nasce, cambia fase o deve aspettare. Il catalogo
-- dei legami è nel codice (engine/core/element_links.go); qui sta ciò che l'organizzazione ha scelto. Una fase vuota
-- vuol dire «quella che il motore riconosce da sé», e così resta giusta anche quando il processo cambia.
create table element_links (
    tenant_id uuid not null default app_tenant() references tenants (id) on delete cascade,
    key text not null check (key ~ '^[a-z][a-z0-9_]{0,59}$'),
    enabled boolean not null,
    from_phase text not null default '' check (length(from_phase) <= 100),
    to_phase text not null default '' check (length(to_phase) <= 100),
    updated_at timestamptz not null default now(),
    updated_by uuid,
    primary key (tenant_id, key),
    foreign key (tenant_id, updated_by) references members (tenant_id, id)
);
create index element_links_updated_by on element_links (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('element_links');
grant select, insert, update on element_links to mytrack_app;

-- Ciò che entra in vigore insieme a una versione del processo: fasi rinominate o tolte, dati, blocchi e legami che le
-- citano (engine/process/version_changes.go). Vuoto = la versione cambia solo il percorso.
alter table process_versions add column changes jsonb not null default '{}'::jsonb;

-- «La richiesta approvata diventa il progetto» era un'impostazione dei progetti: ora è uno dei legami.
insert into element_links (tenant_id, key, enabled)
select tenant_id, 'request_creates_project', false from project_settings where not auto_from_request;
alter table project_settings drop column auto_from_request;
