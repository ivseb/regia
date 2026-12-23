-- Un dato bloccato da una fase si corregge in due modi: riportando indietro l'elemento, che poi si riapprova, oppure sul
-- posto, scrivendo il motivo. Una riga qui vuol dire «sul posto» e dice con quali ruoli sull'elemento; senza riga si torna
-- indietro. La chiave è quella del campo aggiunto dall'organizzazione o del dato del modulo.
create table type_lock_corrections (
    tenant_id uuid not null default app_tenant() references tenants (id) on delete cascade,
    type_id uuid not null,
    data_key text not null check (length(btrim(data_key)) between 1 and 100),
    roles text[] not null check (cardinality(roles) between 1 and 30),
    updated_at timestamptz not null default now(),
    updated_by uuid,
    primary key (tenant_id, type_id, data_key),
    foreign key (tenant_id, type_id) references element_types (tenant_id, id) on delete cascade,
    foreign key (tenant_id, updated_by) references members (tenant_id, id)
);
create index type_lock_corrections_updated_by on type_lock_corrections (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('type_lock_corrections');
grant select, insert, update, delete on type_lock_corrections to mytrack_app;
