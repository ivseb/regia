-- Dove girano le applicazioni, da dove si raggiungono e che cosa le protegge. Serve a dire quali problemi contano di
-- più: lo stesso difetto pesa in modo diverso su un sito aperto a tutti e su un server che nessuno raggiunge.

-- Una piattaforma si descrive una volta e poi si sceglie: «OpenShift produzione», «AWS conto siti pubblici».
create table platforms (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    name text not null check (length(name) between 1 and 120),
    kind text not null default 'other' check (kind in ('openshift', 'kubernetes', 'vm', 'physical', 'cloud_service', 'saas', 'other')),
    provider text not null default '' check (provider in ('', 'on_premises', 'aws', 'azure', 'google', 'proxmox', 'vmware', 'supplier', 'other')),
    location text not null default '' check (length(location) <= 200),
    -- Chi aggiorna il sistema sotto le applicazioni: noi, o chi ce lo fornisce.
    patched_by text not null default '' check (patched_by in ('', 'us', 'provider')),
    team_id uuid,
    end_of_support date,
    note text not null default '' check (length(note) <= 2000),
    archived_at timestamptz,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    primary key (tenant_id, id),
    foreign key (tenant_id, team_id) references org_units(tenant_id, id)
);
create unique index platforms_name on platforms (tenant_id, lower(name)) where archived_at is null;
create index platforms_team on platforms (tenant_id, team_id) where team_id is not null;
select enable_tenant_rls('platforms');
grant select, insert, update, delete on platforms to mytrack_app;

-- Un'installazione può rispondere a più indirizzi, ognuno raggiungibile in modo diverso: il sito è di tutti, la sua
-- console no. url è il primo dell'elenco e exposure il più aperto: chi legge solo quelli resta nel giusto.
alter table installations
    add column platform_id uuid,
    add column addresses jsonb not null default '[]' check (jsonb_typeof(addresses) = 'array'),
    add foreign key (tenant_id, platform_id) references platforms(tenant_id, id),
    drop constraint installations_exposure_check,
    add constraint installations_exposure_check check (exposure in ('', 'internet', 'restricted', 'internal', 'isolated'));
create index installations_platform on installations (tenant_id, platform_id) where platform_id is not null;
update installations set addresses = jsonb_build_array(jsonb_build_object('url', coalesce(url, ''), 'exposure', exposure, 'note', ''))
where coalesce(url, '') <> '' or exposure <> '';

-- La sicurezza può chiedere di correggere un'applicazione perché da Internet ci si può arrivare.
alter table security_asks drop constraint security_asks_kind_check,
    add constraint security_asks_kind_check check (kind in ('exploited', 'release', 'waiver', 'control', 'reach'));

-- Che cosa sta davanti alle applicazioni. Vale solo se blocca davvero (mode) e se qualcuno l'ha provata di recente.
create table protections (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    name text not null check (length(name) between 1 and 120),
    kind text not null check (kind in ('waf', 'firewall', 'access')),
    mode text not null default 'watch' check (mode in ('block', 'watch')),
    team_id uuid,
    note text not null default '' check (length(note) <= 2000),
    verified_at date,
    verified_by uuid,
    verified_note text not null default '' check (length(verified_note) <= 2000),
    verify_days int not null default 180 check (verify_days between 1 and 730),
    archived_at timestamptz,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    primary key (tenant_id, id),
    foreign key (tenant_id, team_id) references org_units(tenant_id, id),
    foreign key (tenant_id, verified_by) references members(tenant_id, id)
);
create unique index protections_name on protections (tenant_id, lower(name)) where archived_at is null;
create index protections_team on protections (tenant_id, team_id) where team_id is not null;
create index protections_verified_by on protections (tenant_id, verified_by) where verified_by is not null;
select enable_tenant_rls('protections');
grant select, insert, update, delete on protections to mytrack_app;

-- Che cosa protegge: tutto ciò che gira su una piattaforma, oppure una sola installazione.
create table protection_targets (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    protection_id uuid not null,
    platform_id uuid,
    installation_id uuid,
    primary key (tenant_id, id),
    foreign key (tenant_id, protection_id) references protections(tenant_id, id) on delete cascade,
    foreign key (tenant_id, platform_id) references platforms(tenant_id, id) on delete cascade,
    foreign key (tenant_id, installation_id) references installations(tenant_id, id) on delete cascade,
    check (num_nonnulls(platform_id, installation_id) = 1)
);
create unique index protection_targets_once on protection_targets (tenant_id, protection_id, coalesce(platform_id, installation_id));
create index protection_targets_platform on protection_targets (tenant_id, platform_id) where platform_id is not null;
create index protection_targets_installation on protection_targets (tenant_id, installation_id) where installation_id is not null;
select enable_tenant_rls('protection_targets');
grant select, insert, update, delete on protection_targets to mytrack_app;

-- Quali problemi ferma, detto dalla sicurezza: un firewall davanti non dice da solo quali attacchi blocca.
create table protection_blocks (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    protection_id uuid not null,
    cve text not null check (length(cve) between 1 and 200),
    note text not null default '' check (length(note) <= 2000),
    declared_by uuid,
    declared_at timestamptz not null default now(),
    primary key (tenant_id, protection_id, cve),
    foreign key (tenant_id, protection_id) references protections(tenant_id, id) on delete cascade,
    foreign key (tenant_id, declared_by) references members(tenant_id, id)
);
create index protection_blocks_cve on protection_blocks (tenant_id, cve);
create index protection_blocks_declared_by on protection_blocks (tenant_id, declared_by) where declared_by is not null;
select enable_tenant_rls('protection_blocks');
grant select, insert, update, delete on protection_blocks to mytrack_app;

-- Le protezioni che valgono oggi: bloccano, sono in uso e la prova non è scaduta.
create function protection_works(p_mode text, p_archived timestamptz, p_verified date, p_days int) returns boolean language sql stable as $$
    select p_mode = 'block' and p_archived is null and p_verified is not null and p_verified + p_days >= current_date
$$;

-- Le installazioni in cui un problema è fermato da una protezione che vale oggi.
create function shielded_installations() returns table(installation_id uuid, cve text) language sql stable as $$
    select distinct i.id, b.cve
    from protection_blocks b
    join protections p on p.tenant_id = b.tenant_id and p.id = b.protection_id and protection_works(p.mode, p.archived_at, p.verified_at, p.verify_days)
    join protection_targets t on t.tenant_id = p.tenant_id and t.protection_id = p.id
    join installations i on i.tenant_id = t.tenant_id and (i.id = t.installation_id or i.platform_id = t.platform_id) and i.retired_at is null
$$;

-- Come prima, ma un'installazione su Internet non accorcia i giorni dei problemi fermati da una protezione che vale. Un
-- problema già usato in attacchi non ne tiene conto: chi attacca prova anche ad aggirarla.
create or replace function vuln_deadlines(p_matrix jsonb, p_dora_percent integer, p_exposed_percent integer, p_exposure_field text, p_exposure_values text[],
    p_exploited_days integer, p_service uuid)
returns table(finding_id uuid, vuln_key bigint, severity text, criticality text, owner_team_id uuid, due_at timestamptz, days integer) language sql stable as $$
    with shields as materialized (
        select s.installation_id, s.cve from shielded_installations() s
    ), facts as (
        select f.id, f.severity, coalesce(a.criticality, 'none') as crit, a.owner_team_id, f.first_seen, coalesce(f.kev_since, f.first_seen) as kev_since,
            case when f.category = 'vulnerability' and f.cve <> ''
                then hashtextextended(coalesce(f.service_id, f.application_element_id)::text || '|' || f.cve, 0) else hashtextextended(f.id::text, 0) end as vuln_key,
            nullif(p_matrix -> f.severity ->> coalesce(a.criticality, 'none'), '')::numeric
                * (case when coalesce(a.supports_critical_function, false) then p_dora_percent::numeric / 100 else 1 end) as base,
            case when f.kev then p_exploited_days::numeric end as kev_base,
            case when (p_exposure_field <> '' and lower(coalesce(ae.fields ->> p_exposure_field, '')) = any(p_exposure_values))
                or exists (select 1 from installations i where i.tenant_id = f.tenant_id and i.service_id = f.service_id and i.exposure = 'internet' and i.retired_at is null
                    and (f.kev or not exists (select 1 from shields s where s.installation_id = i.id and (s.cve = f.cve or s.cve = any(f.aliases)))))
                then p_exposed_percent::numeric / 100 else 1 end as exposed
        from findings f
        left join ext_application a on a.tenant_id = f.tenant_id and a.element_id = f.application_element_id
        left join elements ae on ae.tenant_id = a.tenant_id and ae.id = a.element_id
        where f.stage in ('open', 'taken', 'in_progress') and (p_service is null or f.service_id = p_service)
    ), counted as (
        select x.*, case when x.base is not null then greatest(1, round(x.base * x.exposed))::int end as table_days,
            case when x.kev_base is not null then greatest(1, round(x.kev_base * x.exposed))::int end as kev_days from facts x
    ), dated as (
        select c.*, c.first_seen + c.table_days * interval '1 day' as table_due, c.kev_since + c.kev_days * interval '1 day' as kev_due from counted c
    )
    select d.id, d.vuln_key, d.severity, d.crit, d.owner_team_id, least(d.table_due, d.kev_due),
        case when d.kev_due < d.table_due or d.table_due is null then d.kev_days else d.table_days end
    from dated d
$$;
