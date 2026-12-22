-- Il quaderno di una Discovery: le cose da capire, le piste per capirle e i dati che accompagnano
-- una fonte (quando, con chi, domande, file originale). Il testo resta in discovery_sources.
-- editor_id è chi ha modificato la voce per ultimo: la storia completa sta nel registro.
create table discovery_topics (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    id uuid not null default gen_random_uuid(),
    title text not null check (length(title) between 1 and 160),
    known text not null default '' check (length(known) <= 8000),
    state text not null default 'open' check (state in ('open', 'undecided', 'clear')),
    position integer not null default 0,
    rev integer not null default 1,
    editor_id uuid not null,
    added timestamptz not null default now(),
    changed timestamptz not null default now(),
    primary key (tenant_id, discovery_id, id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, editor_id) references members(tenant_id, id)
);
create index discovery_topics_editor on discovery_topics (tenant_id, editor_id);

-- Una pista può aprirne altre (parent_id), restare in attesa o non portare a niente. Chi si sente è
-- testo libero: fornitori ed ex colleghi non hanno un account.
create table discovery_leads (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    id uuid not null default gen_random_uuid(),
    topic_id uuid not null,
    parent_id uuid,
    kind text not null check (kind in ('person', 'office', 'supplier', 'former', 'document', 'idea')),
    title text not null check (length(title) between 1 and 240),
    note text not null default '' check (length(note) <= 4000),
    suggested_by text not null default '' check (length(suggested_by) <= 160),
    state text not null default 'todo' check (state in ('todo', 'waiting', 'done', 'dead', 'unconfirmed')),
    waiting_since timestamptz,
    rev integer not null default 1,
    editor_id uuid not null,
    added timestamptz not null default now(),
    changed timestamptz not null default now(),
    primary key (tenant_id, discovery_id, id),
    foreign key (tenant_id, discovery_id, topic_id) references discovery_topics(tenant_id, discovery_id, id) on delete cascade,
    foreign key (tenant_id, discovery_id, parent_id) references discovery_leads(tenant_id, discovery_id, id) on delete set null (parent_id),
    foreign key (tenant_id, editor_id) references members(tenant_id, id),
    check ((state = 'waiting') = (waiting_since is not null)),
    check (state <> 'unconfirmed' or kind = 'idea')
);
create index discovery_leads_topic on discovery_leads (tenant_id, discovery_id, topic_id);
create index discovery_leads_parent on discovery_leads (tenant_id, discovery_id, parent_id);
create index discovery_leads_editor on discovery_leads (tenant_id, editor_id);

-- Una riga per fonte, senza versioni: descrive la fonte, non il suo testo. La trascrizione di un incontro è
-- una fonte a sé che lo indica in meeting_id.
create table discovery_materials (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    source_id uuid not null,
    topic_id uuid,
    meeting_id uuid,
    held_at timestamptz,
    people text not null default '' check (length(people) <= 400),
    questions jsonb not null default '[]' check (jsonb_typeof(questions) = 'array'),
    file_name text,
    file_mime text,
    file_size bigint check (file_size >= 0),
    file_sha256 bytea,
    rev integer not null default 1,
    primary key (tenant_id, discovery_id, source_id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, discovery_id, topic_id) references discovery_topics(tenant_id, discovery_id, id) on delete set null (topic_id),
    foreign key (tenant_id, discovery_id, meeting_id) references discovery_materials(tenant_id, discovery_id, source_id) on delete set null (meeting_id),
    check (meeting_id is distinct from source_id),
    check (num_nonnulls(file_name, file_mime, file_size, file_sha256) in (0, 4))
);
create index discovery_materials_meeting on discovery_materials (tenant_id, discovery_id, meeting_id);
create index discovery_materials_topic on discovery_materials (tenant_id, discovery_id, topic_id);

select enable_tenant_rls('discovery_topics');
select enable_tenant_rls('discovery_leads');
select enable_tenant_rls('discovery_materials');
create policy discovery_topic_read on discovery_topics as restrictive for select using (discovery_visible(discovery_id));
create policy discovery_lead_read on discovery_leads as restrictive for select using (discovery_visible(discovery_id));
-- I dati di una fonte si leggono solo se si legge la fonte: la regola di discovery_sources vale anche qui.
create policy discovery_material_read on discovery_materials as restrictive for select using (
    exists (select from discovery_sources s where s.discovery_id = discovery_materials.discovery_id and s.id = source_id));
grant select, insert, update, delete on discovery_topics, discovery_leads, discovery_materials to mytrack_app;
