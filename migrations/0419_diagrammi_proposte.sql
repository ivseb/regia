-- Le revisioni conservano le scelte grafiche. I dati del catalogo sono sempre letti
-- con i permessi correnti. La cancellazione della vista rimuove anche le revisioni.
create table diagram_revisions (
 tenant_id uuid not null, diagram_id uuid not null, version integer not null,
 name text not null, kind text not null, description text not null,
 layout jsonb not null, updated_at timestamptz not null, updated_by uuid,
 primary key(tenant_id,diagram_id,version),
 foreign key(tenant_id,diagram_id) references diagrams(tenant_id,id) on delete cascade
);
select enable_tenant_rls('diagram_revisions');

create table diagram_refs (
 tenant_id uuid not null, diagram_id uuid not null, element_id uuid not null,
 primary key(tenant_id,diagram_id,element_id),
 foreign key(tenant_id,diagram_id) references diagrams(tenant_id,id) on delete cascade,
 foreign key(tenant_id,element_id) references elements(tenant_id,id) on delete cascade
);
create index diagram_refs_element on diagram_refs(tenant_id,element_id);
select enable_tenant_rls('diagram_refs');
