-- Una domanda fatta al codice del prodotto. La risposta diventa una fonte della Discovery (source_id), così si cita,
-- si cerca e si vede nella storia come il resto; qui restano la revisione letta, le prove e com'è andata.
-- repository è vuoto se la scelta la fa Regia; production chiede la versione installata in produzione.
create table discovery_lookups (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    id uuid not null default gen_random_uuid(),
    member_id uuid not null default app_member(),
    question text not null check (length(question) between 1 and 1000),
    topic_id uuid,
    repository text not null default '' check (length(repository) <= 240),
    production boolean not null default false,
    state text not null default 'asked' check (state in ('asked', 'running', 'done', 'failed')),
    -- looking è ciò che si sta leggendo in questo momento.
    looking text not null default '' check (length(looking) <= 300),
    error text not null default '' check (length(error) <= 80),
    targets jsonb not null default '[]' check (jsonb_typeof(targets) = 'array'),
    outcome text not null default '' check (outcome in ('', 'yes', 'partial', 'no')),
    result jsonb not null default '{}' check (jsonb_typeof(result) = 'object'),
    source_id uuid,
    cost numeric(12,6) not null default 0 check (cost >= 0),
    tries integer not null default 0,
    lease timestamptz,
    asked timestamptz not null default now(),
    finished timestamptz,
    primary key (tenant_id, discovery_id, id),
    foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade,
    foreign key (tenant_id, discovery_id, topic_id) references discovery_topics(tenant_id, discovery_id, id) on delete set null (topic_id),
    foreign key (tenant_id, member_id) references members(tenant_id, id),
    check ((state = 'done') = (source_id is not null and outcome <> ''))
);
create index discovery_lookups_member on discovery_lookups (tenant_id, member_id);
create index discovery_lookups_topic on discovery_lookups (tenant_id, discovery_id, topic_id);
create index discovery_lookups_source on discovery_lookups (tenant_id, discovery_id, source_id);
create index discovery_lookups_due on discovery_lookups (asked) where state in ('asked', 'running');
select enable_tenant_rls('discovery_lookups');
-- Se la risposta è stata resa personale o tolta, la domanda sparisce con lei.
create policy discovery_lookup_read on discovery_lookups as restrictive for select using (discovery_visible(discovery_id) and (source_id is null or
    exists (select from discovery_sources s where s.discovery_id = discovery_lookups.discovery_id and s.id = source_id)));
grant select, insert, update, delete on discovery_lookups to mytrack_app;
