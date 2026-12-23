-- I servizi che non sono nostri e che usiamo: quelli in abbonamento, quelli chiamati dalle applicazioni, il codice di altri
-- nelle nostre pagine. Il fornitore è testo libero e i tipi sono generici: non c'è un elenco chiuso di marchi.
create table external_services (
    tenant_id uuid not null references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    name text not null check (length(name) between 1 and 200),
    provider text not null default '' check (length(provider) <= 200),
    -- Come lo usiamo: saas, ci entrano le persone; call, lo chiamano le applicazioni; page, il suo codice gira nelle nostre
    -- pagine, davanti a chi le visita. Vuoto se non si sa.
    way text not null default '' check (way in ('', 'saas', 'call', 'page')),
    purpose text not null default '' check (length(purpose) <= 500),
    -- Chi ci entra, a parole: «240 persone delle Vendite».
    people text not null default '' check (length(people) <= 200),
    -- Che dati vede. Vuoto se non si sa; usage, come si naviga; personal, dati di persone; sensitive, dati particolari
    -- (salute, pagamenti, credenziali).
    data_level text not null default '' check (data_level in ('', 'none', 'usage', 'personal', 'sensitive')),
    data text not null default '' check (length(data) <= 500),
    region text not null default '' check (region in ('', 'eu', 'outside')),
    owner_id uuid,
    -- terms: condizioni accettate in linea, senza un contratto firmato.
    agreement text not null default '' check (agreement in ('', 'contract', 'terms', 'none')),
    agreement_ref text not null default '' check (length(agreement_ref) <= 200),
    agreement_until date,
    -- Il fornitore del registro dei rischi, se c'è: il contratto si legge da lì.
    provider_element_id uuid,
    -- Gli indirizzi a cui risponde, per riconoscerlo quando lo trova una pipeline.
    addresses text[] not null default '{}' check (cardinality(addresses) <= 50),
    -- ours: era un indirizzo nostro, non va più segnalato.
    status text not null default 'active' check (status in ('active', 'retired', 'ours')),
    status_note text not null default '' check (length(status_note) <= 2000),
    status_by uuid,
    status_at timestamptz,
    -- Trovato da una pipeline e non ancora descritto da nessuno: recorded_at è vuoto.
    recorded_by uuid,
    recorded_at timestamptz,
    -- Che cosa manca e va bene così, con il perché.
    accepted text[] not null default '{}',
    accepted_note text not null default '' check (length(accepted_note) <= 2000),
    accepted_by uuid,
    accepted_at timestamptz,
    -- A chi si è chiesto di sistemarlo, e quando non è mancato più niente.
    asked_to uuid,
    asked_by uuid,
    asked_at timestamptz,
    asked_message text not null default '' check (length(asked_message) <= 2000),
    settled_at timestamptz,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    primary key (tenant_id, id),
    foreign key (tenant_id, owner_id) references members(tenant_id, id),
    foreign key (tenant_id, provider_element_id) references elements(tenant_id, id),
    foreign key (tenant_id, status_by) references members(tenant_id, id),
    foreign key (tenant_id, recorded_by) references members(tenant_id, id),
    foreign key (tenant_id, accepted_by) references members(tenant_id, id),
    foreign key (tenant_id, asked_to) references members(tenant_id, id),
    foreign key (tenant_id, asked_by) references members(tenant_id, id)
);
select enable_tenant_rls('external_services');
grant select, insert, update, delete on external_services to mytrack_app;
create index external_services_owner on external_services (tenant_id, owner_id) where owner_id is not null;
create index external_services_provider on external_services (tenant_id, provider_element_id) where provider_element_id is not null;
create index external_services_status_by on external_services (tenant_id, status_by) where status_by is not null;
create index external_services_recorded_by on external_services (tenant_id, recorded_by) where recorded_by is not null;
create index external_services_accepted_by on external_services (tenant_id, accepted_by) where accepted_by is not null;
create index external_services_asked_to on external_services (tenant_id, asked_to) where asked_to is not null;
create index external_services_asked_by on external_services (tenant_id, asked_by) where asked_by is not null;

-- Le applicazioni che lo usano, dette da una persona.
create table external_service_uses (
    tenant_id uuid not null references tenants(id) on delete cascade,
    external_service_id uuid not null,
    application_id uuid not null,
    declared_by uuid,
    declared_at timestamptz not null default now(),
    primary key (tenant_id, external_service_id, application_id),
    foreign key (tenant_id, external_service_id) references external_services(tenant_id, id) on delete cascade,
    foreign key (tenant_id, application_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, declared_by) references members(tenant_id, id)
);
select enable_tenant_rls('external_service_uses');
grant select, insert, update, delete on external_service_uses to mytrack_app;
create index external_service_uses_application on external_service_uses (tenant_id, application_id);
create index external_service_uses_declared_by on external_service_uses (tenant_id, declared_by) where declared_by is not null;

-- Dove lo trovano le pipeline: la parte dell'applicazione e l'ambiente, vuoto per ciò che si vede nella build.
create table external_service_sightings (
    tenant_id uuid not null references tenants(id) on delete cascade,
    external_service_id uuid not null,
    service_id uuid not null,
    environment text not null default '' check (length(environment) <= 100),
    first_seen_at timestamptz not null default now(),
    last_seen_at timestamptz not null default now(),
    -- Un controllo completo successivo non l'ha più trovato.
    gone_at timestamptz,
    primary key (tenant_id, external_service_id, service_id, environment),
    foreign key (tenant_id, external_service_id) references external_services(tenant_id, id) on delete cascade,
    foreign key (tenant_id, service_id) references services(tenant_id, id) on delete cascade
);
select enable_tenant_rls('external_service_sightings');
grant select, insert, update, delete on external_service_sightings to mytrack_app;
create index external_service_sightings_service on external_service_sightings (tenant_id, service_id, environment);
