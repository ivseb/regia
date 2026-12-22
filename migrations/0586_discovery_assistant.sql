-- L'assistente di una Discovery: che cosa ha letto, che cosa propone, quanto è costato e le conversazioni.
-- reader_id è chi ha chiesto la lettura automatica del materiale comune: si legge con i suoi permessi, e se li perde
-- la lettura si ferma. ai_limit è la spesa massima di un mese, in dollari.
alter table discoveries add column reader_id uuid;
alter table discoveries add column ai_limit numeric(8,2) not null default 50 check (ai_limit between 0 and 10000);
alter table discoveries add foreign key (tenant_id, reader_id) references members(tenant_id, id);
create index discoveries_reader on discoveries (tenant_id, reader_id);

-- Una riga per versione letta. lease dice fino a quando la lettura in corso è di chi l'ha presa: se il servizio si
-- ferma a metà, un altro giro la riprende.
create table discovery_readings (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    source_id uuid not null,
    version integer not null,
    state text not null default 'asked' check (state in ('asked', 'running', 'done', 'failed')),
    member_id uuid not null,
    error text not null default '' check (length(error) <= 80),
    tries integer not null default 0,
    lease timestamptz,
    asked timestamptz not null default now(),
    finished timestamptz,
    primary key (tenant_id, discovery_id, source_id, version),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id)
);
create index discovery_readings_member on discovery_readings (tenant_id, member_id);
create index discovery_readings_due on discovery_readings (asked) where state in ('asked', 'running');

-- Un punto, una pista o una domanda trovati in una fonte. Finché una persona non decide non entrano da nessuna parte.
-- quote sono le parole esatte della fonte; moment è il minuto, se la fonte è una trascrizione.
create table discovery_suggestions (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    id uuid not null default gen_random_uuid(),
    source_id uuid not null,
    version integer not null,
    position integer not null,
    kind text not null check (kind in ('fact', 'opinion', 'idea', 'lead', 'question')),
    lead_kind text not null default '' check (lead_kind in ('', 'person', 'office', 'supplier', 'former', 'document', 'idea')),
    topic_id uuid,
    new_topic text not null default '' check (length(new_topic) <= 160),
    text text not null check (length(text) between 1 and 600),
    why text not null default '' check (length(why) <= 600),
    quote text not null default '' check (length(quote) <= 1200),
    moment text not null default '' check (length(moment) <= 12),
    state text not null default 'new' check (state in ('new', 'accepted', 'discarded')),
    lead_id uuid,
    rev integer not null default 1,
    decider_id uuid,
    decided_at timestamptz,
    primary key (tenant_id, discovery_id, id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, discovery_id, topic_id) references discovery_topics(tenant_id, discovery_id, id) on delete set null (topic_id),
    foreign key (tenant_id, discovery_id, lead_id) references discovery_leads(tenant_id, discovery_id, id) on delete set null (lead_id),
    foreign key (tenant_id, decider_id) references members(tenant_id, id),
    check ((state = 'new') = (decider_id is null) and (decider_id is null) = (decided_at is null)),
    check ((kind = 'lead') = (lead_kind <> ''))
);
create index discovery_suggestions_source on discovery_suggestions (tenant_id, discovery_id, source_id, position);
create index discovery_suggestions_topic on discovery_suggestions (tenant_id, discovery_id, topic_id);
create index discovery_suggestions_lead on discovery_suggestions (tenant_id, discovery_id, lead_id);
create index discovery_suggestions_decider on discovery_suggestions (tenant_id, decider_id);

-- Ogni uso dell'AI in una Discovery, per il tetto di spesa del mese.
create table discovery_uses (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    id uuid not null default gen_random_uuid(),
    member_id uuid not null,
    kind text not null check (kind in ('read', 'tidy', 'prepare', 'ask', 'code')),
    cost numeric(12,6) not null check (cost >= 0),
    tokens bigint not null check (tokens >= 0),
    at timestamptz not null default now(),
    primary key (tenant_id, discovery_id, id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id)
);
create index discovery_uses_month on discovery_uses (tenant_id, discovery_id, at);
create index discovery_uses_member on discovery_uses (tenant_id, member_id);

-- Le conversazioni sono di chi le fa. own_notes e company sono le scelte fatte all'inizio, insieme al consenso:
-- comprendere le proprie note personali e ciò che Regia sa dell'azienda.
create table discovery_chats (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    id uuid not null default gen_random_uuid(),
    member_id uuid not null default app_member(),
    title text not null check (length(title) between 1 and 160),
    own_notes boolean not null default false,
    company boolean not null default false,
    added timestamptz not null default now(),
    changed timestamptz not null default now(),
    primary key (tenant_id, discovery_id, id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, member_id) references members(tenant_id, id)
);
create index discovery_chats_member on discovery_chats (tenant_id, member_id, discovery_id, changed);
create table discovery_messages (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    chat_id uuid not null,
    seq integer not null,
    question text not null check (length(question) between 1 and 2000),
    answer jsonb not null check (jsonb_typeof(answer) = 'object'),
    at timestamptz not null default now(),
    primary key (tenant_id, discovery_id, chat_id, seq),
    foreign key (tenant_id, discovery_id, chat_id) references discovery_chats(tenant_id, discovery_id, id) on delete cascade
);

-- Chi aveva spento l'AI per le bozze l'aveva spenta anche per le Discovery: resta spenta.
update ai_settings set routes = routes || '{"discovery": {"disabled": true}, "discovery_read": {"disabled": true}, "discovery_code": {"disabled": true}}'::jsonb
where routes -> 'drafts' ->> 'disabled' = 'true';

-- Le sintesi intermedie della conversazione precedente non servono più.
drop table discovery_summaries;

select enable_tenant_rls('discovery_readings');
select enable_tenant_rls('discovery_suggestions');
select enable_tenant_rls('discovery_uses');
select enable_tenant_rls('discovery_chats');
select enable_tenant_rls('discovery_messages');
-- Letture e proposte si vedono solo se si vede la fonte da cui vengono.
create policy discovery_reading_read on discovery_readings as restrictive for select using (
    exists (select from discovery_sources s where s.discovery_id = discovery_readings.discovery_id and s.id = source_id));
create policy discovery_suggestion_read on discovery_suggestions as restrictive for select using (
    exists (select from discovery_sources s where s.discovery_id = discovery_suggestions.discovery_id and s.id = source_id));
create policy discovery_use_read on discovery_uses as restrictive for select using (discovery_visible(discovery_id));
create policy discovery_chat_own on discovery_chats as restrictive for all using (member_id = app_member() and discovery_visible(discovery_id));
create policy discovery_message_own on discovery_messages as restrictive for all using (
    exists (select from discovery_chats c where c.discovery_id = discovery_messages.discovery_id and c.id = chat_id));
grant select, insert, update, delete on discovery_readings, discovery_suggestions, discovery_uses, discovery_chats, discovery_messages to mytrack_app;
