-- La delega segue la singola associazione confermata. La rimozione dell'associazione revoca anche le deleghe.
create table application_source_readers (
    tenant_id uuid not null default app_tenant(),
    source text not null,
    member_id uuid,
    group_id uuid,
    id uuid not null default gen_random_uuid(),
    primary key (tenant_id, id),
    check (num_nonnulls(member_id, group_id) = 1),
    foreign key (tenant_id, source) references application_sources(tenant_id, source) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id) on delete cascade,
    foreign key (tenant_id, group_id) references groups(tenant_id, id) on delete cascade,
    unique (tenant_id, source, member_id),
    unique (tenant_id, source, group_id)
);
create index application_source_reader_member on application_source_readers(tenant_id,member_id) where member_id is not null;
create index application_source_reader_group on application_source_readers(tenant_id,group_id) where group_id is not null;
select enable_tenant_rls('application_source_readers');
