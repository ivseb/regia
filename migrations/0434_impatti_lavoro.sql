-- Tracciabilità aggiuntiva. L'origine e la contabilità rimangono nel piano.
create table project_impact_links (
 tenant_id uuid not null default app_tenant(),
 package_id uuid not null,
 impact_id uuid not null,
 created_by uuid not null,
 created_at timestamptz not null default now(),
 primary key (tenant_id, package_id, impact_id),
 foreign key(tenant_id,package_id) references ext_work_package(tenant_id,element_id) on delete cascade,
 foreign key(tenant_id,impact_id) references ext_impact(tenant_id,element_id) on delete cascade
);
select enable_tenant_rls('project_impact_links');
create index project_links_by_impact on project_impact_links(tenant_id, impact_id);
