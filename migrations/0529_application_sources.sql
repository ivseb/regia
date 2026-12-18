-- Il ramo di analisi non cambia il ramo di sincronizzazione delle pipeline.
create table application_sources (
    tenant_id uuid not null default app_tenant(),
    application_id uuid not null,
    source text not null,
    repository_id uuid,
    branch text not null default '',
    enabled boolean not null default false,
    revision uuid not null default gen_random_uuid(),
    primary key (tenant_id, source),
    unique (tenant_id, repository_id),
    foreign key (tenant_id, application_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, repository_id) references connector_repositories(tenant_id, id) on delete cascade,
    check (length(source) between 3 and 220 and length(branch) <= 180),
    check (repository_id is not null or source like 'https://github.com/%')
);
create index application_sources_app on application_sources(tenant_id, application_id);
select enable_tenant_rls('application_sources');

-- Un consenso non segue un repository trasferito a un'altra applicazione.
create function reset_application_source() returns trigger language plpgsql as $$
begin
    if old.application_element_id is distinct from new.application_element_id
       or old.full_name is distinct from new.full_name or old.integration_id is distinct from new.integration_id
       or new.mapping_status <> 'confirmed' then
        delete from application_sources where tenant_id = old.tenant_id and repository_id = old.id;
    end if;
    return new;
end $$;
create trigger reset_application_source after update of application_element_id, mapping_status, full_name, integration_id
    on connector_repositories for each row execute function reset_application_source();
