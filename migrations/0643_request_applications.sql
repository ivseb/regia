-- Le applicazioni che il documento di una Discovery cita, tenute sulla richiesta anche quando non sono da cambiare o in
-- Architettura non ci sono ancora: chi ne analizza gli impatti vede tutto il lavoro, non solo ciò che è già registrato.
-- effect dice che cosa le succede; dropped che qualcuno l'ha tolta dall'elenco, e non torna aggiornando la richiesta.
create table request_applications (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    request_id uuid not null,
    application_id uuid,
    name text not null check (length(name) between 1 and 200),
    effect text not null check (effect in ('new', 'change', 'same', 'unsure')),
    note text not null default '' check (length(note) <= 1000),
    ordinal integer not null default 0,
    dropped boolean not null default false,
    primary key (tenant_id, id),
    foreign key (tenant_id, request_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, application_id) references elements(tenant_id, id) on delete set null (application_id)
);
create unique index request_applications_name on request_applications (tenant_id, request_id, lower(name));
create index request_applications_application on request_applications (tenant_id, application_id) where application_id is not null;
select enable_tenant_rls('request_applications');
grant select, insert, update, delete on request_applications to mytrack_app;

-- Che cosa bisogna cambiare in un'applicazione proposta: lo scrive l'AI quando qualcuno lo chiede, o una persona. Quando
-- l'impatto nasce diventa la sua nota.
alter table impact_ai_proposals add column changes text not null default '' check (length(changes) <= 4000);

-- Le richieste già nate da un documento. Se dopo la pubblicazione il documento è cambiato non si toccano: le applicazioni
-- arrivano con il prossimo aggiornamento della richiesta.
insert into request_applications (tenant_id, request_id, application_id, name, effect, note, ordinal)
select p.tenant_id, p.request_id, e.id, left(a.app->>'name', 200), a.app->>'effect', left(coalesce(a.app->>'note', ''), 1000), a.ordinal
from (select distinct on (tenant_id, request_id) * from discovery_publications order by tenant_id, request_id, at desc) p
join discovery_notes n on n.tenant_id = p.tenant_id and n.discovery_id = p.discovery_id and n.id = p.candidate_id
    and n.version = p.version and n.content->>'document' = 'true'
join discovery_documents d on d.tenant_id = p.tenant_id and d.discovery_id = p.discovery_id and d.state = 'done' and d.built <= p.at
cross join lateral jsonb_array_elements(case when jsonb_typeof(d.content->'apps') = 'array' then d.content->'apps' else '[]' end)
    with ordinality as a(app, ordinal)
left join elements e on e.tenant_id = p.tenant_id and e.id::text = a.app->>'id' and e.deleted_at is null
where a.app->>'effect' in ('new', 'change', 'same', 'unsure') and coalesce(a.app->>'name', '') <> ''
  and not exists (select from discovery_document_edits x where x.tenant_id = p.tenant_id and x.discovery_id = p.discovery_id and x.at > p.at)
on conflict do nothing;
