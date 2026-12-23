-- Il racconto di una richiesta: ogni riga è ciò che la persona ha detto e ciò che l'AI ha risposto e chiesto.
create table guided_turns (
    tenant_id uuid not null default app_tenant(),
    draft_id uuid not null,
    n integer not null,
    author_id uuid not null,
    said text not null default '',
    -- La persona ha risposto «non lo so».
    unknown boolean not null default false,
    file_name text not null default '',
    file_text text not null default '',
    reply text not null default '',
    question text not null default '',
    -- Il campo della richiesta di cui parla la domanda.
    about text not null default '',
    choices text[] not null default '{}',
    -- Chi potrebbe sapere ciò che la persona non sa, e il messaggio da mandargli.
    ask_who text not null default '',
    ask_text text not null default '',
    cost_usd numeric(12, 6) not null default 0,
    at timestamp with time zone not null default now(),
    primary key (tenant_id, draft_id, n),
    foreign key (tenant_id, draft_id) references guided_drafts (tenant_id, id) on delete cascade,
    foreign key (tenant_id, author_id) references members (tenant_id, id)
);
create index guided_turns_author on guided_turns (tenant_id, author_id);
select enable_tenant_rls('guided_turns');
grant select, insert, update, delete on guided_turns to mytrack_app;
