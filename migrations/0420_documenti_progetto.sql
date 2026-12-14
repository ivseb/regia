-- L'identità di un documento è dell'organizzazione, non del singolo PM.
-- Le revisioni non sono allegati: sono estratti e decisioni verificati dall'utente.
create table project_briefs (
 tenant_id uuid not null,
 project_id uuid not null,
 revision integer not null check (revision>0),
 digest text not null,
 extract_digest text not null,
 signature bigint[] not null,
 content jsonb not null,
 created_by uuid not null,
 created_at timestamptz not null default now(),
 primary key (tenant_id,project_id,revision),
 unique (tenant_id,digest),
 foreign key(tenant_id,project_id) references elements(tenant_id,id) on delete cascade
);
create index project_briefs_extract on project_briefs(tenant_id,extract_digest);
create index project_briefs_signature on project_briefs using gin(signature);
select enable_tenant_rls('project_briefs');
