-- Il documento di una Discovery: che cosa si chiede, che cosa tocca, che cosa manca per decidere. Lo scrive l'AI a partire
-- dal quadro, una riga per Discovery, e ogni aggiornamento la riscrive. picture_rev è il quadro da cui nasce, sources le
-- fonti lette («id:versione»). lease vale come per il quadro: se il servizio si ferma a metà, un altro giro riprende.
create table discovery_documents (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    state text not null default 'asked' check (state in ('asked', 'running', 'done', 'failed')),
    member_id uuid not null,
    error text not null default '' check (length(error) <= 80),
    tries integer not null default 0,
    lease timestamptz,
    asked timestamptz not null default now(),
    built timestamptz,
    picture_rev integer not null default 0,
    sources text[] not null default '{}',
    content jsonb not null default '{}' check (jsonb_typeof(content) = 'object'),
    rev integer not null default 0,
    primary key (tenant_id, discovery_id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id)
);
create index discovery_documents_member on discovery_documents (tenant_id, member_id);
create index discovery_documents_due on discovery_documents (asked) where state in ('asked', 'running');

-- Ciò che una persona ha scritto, tolto o aggiunto nel documento. Resta anche quando l'AI lo riscrive: per questo sta a
-- parte. piece è la parte («part:scope») o l'applicazione («app:<id>», «app:~<nome>» se non è nel catalogo).
create table discovery_document_edits (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    piece text not null check (length(piece) between 5 and 200),
    content jsonb not null check (jsonb_typeof(content) = 'object'),
    member_id uuid not null default app_member(),
    at timestamptz not null default now(),
    primary key (tenant_id, discovery_id, piece),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id)
);
create index discovery_document_edits_member on discovery_document_edits (tenant_id, member_id);

alter table discovery_uses drop constraint discovery_uses_kind_check;
alter table discovery_uses add constraint discovery_uses_kind_check check (kind in ('read', 'tidy', 'prepare', 'ask', 'code', 'picture', 'name', 'document'));

select enable_tenant_rls('discovery_documents');
select enable_tenant_rls('discovery_document_edits');
create policy discovery_document_read on discovery_documents as restrictive for select using (discovery_visible(discovery_id));
create policy discovery_document_edit_read on discovery_document_edits as restrictive for select using (discovery_visible(discovery_id));
grant select, insert, update, delete on discovery_documents, discovery_document_edits to mytrack_app;
