-- Pilota ad adesione esplicita. Le modifiche sono salvate in ordine e nessun
-- testo di una bozza entra negli indici degli elementi o nel registro di audit.
create table guided_settings (
 tenant_id uuid primary key default app_tenant(),
 enabled boolean not null default false
);
select enable_tenant_rls('guided_settings');

create table guided_drafts (
 tenant_id uuid not null default app_tenant(),
 id uuid not null default gen_random_uuid(),
 owner_id uuid not null,
 collaborators uuid[] not null default '{}',
 revision integer not null default 1,
 stage text not null check(stage in ('idea','demand')),
 request_id uuid,
 published_id uuid,
 -- Il portale elimina la sua bozza nella transazione di invio. Manteniamo il riferimento
 -- fino all'associazione alla richiesta. Una cancellazione volontaria riapre la guida.
 portal_id uuid,
 unique(tenant_id, portal_id),
 answers jsonb not null default '{}',
 updated_at timestamptz not null default now(),
 primary key (tenant_id,id),
 foreign key(tenant_id,owner_id) references members(tenant_id,id),
 foreign key(tenant_id,request_id) references ext_demand(tenant_id,element_id) on delete cascade,
 foreign key(tenant_id,published_id) references ext_demand(tenant_id,element_id) on delete cascade,
 check ((stage='demand')=(request_id is not null))
);
select enable_tenant_rls('guided_drafts');
create index guided_by_owner on guided_drafts(tenant_id,owner_id,updated_at desc);
create unique index guided_one_demand on guided_drafts(tenant_id,request_id) where request_id is not null;
create index guided_by_member on guided_drafts using gin(collaborators);

create table guided_edits (
 tenant_id uuid not null default app_tenant(),
 draft_id uuid not null,
 revision int not null,
 author_id uuid not null,
 field text not null,
 content text not null,
 at timestamptz not null default now(),
 primary key (tenant_id,draft_id,revision),
 foreign key(tenant_id,draft_id) references guided_drafts(tenant_id,id) on delete cascade,
 foreign key(tenant_id,author_id) references members(tenant_id,id)
);
select enable_tenant_rls('guided_edits');
