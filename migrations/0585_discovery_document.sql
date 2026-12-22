-- Il documento di una Discovery: per ogni cosa da capire il testo con le sue fonti, le scelte aperte e ciò che serve.
-- cites sono riferimenti «id:versione» a fonti comuni. area dice da che parte dell'azienda viene una fonte: il
-- documento cita quella e non il nome delle persone.
alter table discovery_topics add column cites text[] not null default '{}' check (cardinality(cites) <= 80);
alter table discovery_topics drop constraint discovery_topics_known_check;
alter table discovery_topics add constraint discovery_topics_known_check check (length(known) <= 32000);
alter table discovery_materials add column area text not null default '' check (length(area) <= 160);

create table discovery_topic_versions (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    topic_id uuid not null,
    version integer not null,
    title text not null,
    known text not null,
    editor_id uuid not null,
    at timestamptz not null,
    primary key (tenant_id, discovery_id, topic_id, version),
    foreign key (tenant_id, discovery_id, topic_id) references discovery_topics(tenant_id, discovery_id, id) on delete cascade,
    foreign key (tenant_id, editor_id) references members(tenant_id, id)
);
create index discovery_topic_versions_editor on discovery_topic_versions (tenant_id, editor_id);

-- options è un elenco di {text, who, cites}; chosen è la posizione dell'alternativa scelta, a partire da 0.
create table discovery_decisions (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    id uuid not null default gen_random_uuid(),
    topic_id uuid not null,
    question text not null check (length(question) between 1 and 240),
    options jsonb not null check (jsonb_typeof(options) = 'array'),
    chosen integer check (chosen >= 0),
    decider_id uuid,
    decided_at timestamptz,
    rev integer not null default 1,
    editor_id uuid not null,
    added timestamptz not null default now(),
    changed timestamptz not null default now(),
    primary key (tenant_id, discovery_id, id),
    foreign key (tenant_id, discovery_id, topic_id) references discovery_topics(tenant_id, discovery_id, id) on delete cascade,
    foreign key (tenant_id, decider_id) references members(tenant_id, id),
    foreign key (tenant_id, editor_id) references members(tenant_id, id),
    check (num_nonnulls(chosen, decider_id, decided_at) in (0, 3))
);
create index discovery_decisions_topic on discovery_decisions (tenant_id, discovery_id, topic_id);
create index discovery_decisions_decider on discovery_decisions (tenant_id, decider_id);
create index discovery_decisions_editor on discovery_decisions (tenant_id, editor_id);

create table discovery_needs (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    discovery_id uuid not null,
    id uuid not null default gen_random_uuid(),
    topic_id uuid not null,
    text text not null check (length(text) between 1 and 500),
    note text not null default '' check (length(note) <= 1000),
    rev integer not null default 1,
    editor_id uuid not null,
    added timestamptz not null default now(),
    changed timestamptz not null default now(),
    primary key (tenant_id, discovery_id, id),
    foreign key (tenant_id, discovery_id, topic_id) references discovery_topics(tenant_id, discovery_id, id) on delete cascade,
    foreign key (tenant_id, editor_id) references members(tenant_id, id)
);
create index discovery_needs_topic on discovery_needs (tenant_id, discovery_id, topic_id);
create index discovery_needs_editor on discovery_needs (tenant_id, editor_id);

-- Le Discovery esistenti passano nella forma nuova: Vision, domande e decisioni diventano cose da capire, con lo
-- stesso identificativo e le versioni precedenti; le analisi diventano note del materiale. I candidati restano dove sono.
-- La migrazione tratta le righe di tutte le organizzazioni: il proprietario delle tabelle salta i criteri di riga
-- solo finché non sono forzati.
alter table discovery_notes no force row level security;
alter table discovery_topics no force row level security;
alter table discovery_sources no force row level security;

create temporary table discovery_transfer on commit drop as
select n.tenant_id, n.discovery_id, n.id, n.version, n.author_id, n.kind, n.added,
    n.content->>'title' as title,
    concat_ws(E'\n\n',
        nullif(btrim(n.content->>'body'), ''),
        nullif(btrim(n.content->>'answer'), ''),
        (select string_agg('- ' || r.value, E'\n' order by r.ordinality)
            from jsonb_array_elements_text(coalesce(n.content->'requirements', '[]')) with ordinality r),
        nullif(btrim(n.content->>'criteria'), ''),
        nullif(btrim(n.content->>'impacts'), ''),
        nullif(btrim(n.content->>'estimate'), ''),
        (select string_agg('- ' || concat_ws(' · ', k.value->>'title', nullif(k.value->>'app', ''),
                nullif(concat_ws(' – ', nullif(k.value->>'start', ''), nullif(k.value->>'end', '')), ''), nullif(k.value->>'days', '0') || ' gg'), E'\n' order by k.ordinality)
            from jsonb_array_elements(coalesce(n.content->'tasks', '[]')) with ordinality k)) as body,
    array(select jsonb_array_elements_text(coalesce(n.content->'evidence', '[]'))) as cites,
    coalesce((n.content->>'confirmed')::boolean, false) as confirmed,
    n.version = max(n.version) over (partition by n.tenant_id, n.discovery_id, n.id) as latest
from discovery_notes n where n.kind <> 'candidate';

insert into discovery_topics(tenant_id, discovery_id, id, title, known, state, position, rev, editor_id, added, changed, cites)
select x.tenant_id, x.discovery_id, x.id, x.title, x.body,
    case when x.confirmed then 'clear' when x.kind = 'decision' then 'undecided' else 'open' end,
    coalesce((select max(t.position) from discovery_topics t where t.tenant_id = x.tenant_id and t.discovery_id = x.discovery_id), 0)
        + row_number() over (partition by x.tenant_id, x.discovery_id order by x.kind <> 'vision', x.added, x.id),
    x.version, x.author_id, x.added, x.added, x.cites
from discovery_transfer x where x.latest and x.kind <> 'analysis';

insert into discovery_topic_versions(tenant_id, discovery_id, topic_id, version, title, known, editor_id, at)
select tenant_id, discovery_id, id, version, title, body, author_id, added from discovery_transfer where not latest and kind <> 'analysis';

-- Le fonti di un'analisi si leggono in fondo alla nota: una nota non ha riferimenti propri.
insert into discovery_sources(tenant_id, discovery_id, id, version, author_id, title, kind, body, digest, private, added)
select y.tenant_id, y.discovery_id, y.id, y.version, y.author_id, y.title, 'note', y.text,
    encode(sha256(convert_to(btrim(regexp_replace(y.text, '\s+', ' ', 'g')), 'UTF8')), 'hex'), false, y.added
from (select x.*, concat_ws(E'\n\n', x.body, (select string_agg('[' || s.title || ' · v' || s.version || ']', E'\n' order by s.title)
        from discovery_sources s where s.tenant_id = x.tenant_id and s.discovery_id = x.discovery_id and s.id::text || ':' || s.version = any(x.cites))) as text
    from discovery_transfer x where x.kind = 'analysis') y;

delete from discovery_notes where kind <> 'candidate';

alter table discovery_notes force row level security;
alter table discovery_topics force row level security;
alter table discovery_sources force row level security;

select enable_tenant_rls('discovery_topic_versions');
select enable_tenant_rls('discovery_decisions');
select enable_tenant_rls('discovery_needs');
create policy discovery_topic_version_read on discovery_topic_versions as restrictive for select using (discovery_visible(discovery_id));
create policy discovery_decision_read on discovery_decisions as restrictive for select using (discovery_visible(discovery_id));
create policy discovery_need_read on discovery_needs as restrictive for select using (discovery_visible(discovery_id));
grant select, insert, update, delete on discovery_topic_versions, discovery_decisions, discovery_needs to mytrack_app;
