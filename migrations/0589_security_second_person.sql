-- «Non ci riguarda» e «falso positivo» tolgono un problema dal lavoro da fare e dai controlli prima del rilascio. Sopra
-- una soglia può servire la conferma di una seconda persona della sicurezza: finché manca, il problema resta aperto.
-- La soglia parte spenta, e vale per ciò che si dichiara da quando si accende.
alter table vuln_policy
    add column second_person text not null default 'off' check (second_person in ('off', 'critical', 'high')),
    add column second_person_since timestamptz,
    -- Giorni per correggere un problema già usato in attacchi, qualunque sia la sua casella nella tabella.
    add column exploited_days int check (exploited_days between 1 and 90);

alter table vuln_statements
    add column confirmed_by uuid,
    add column confirmed_at timestamptz,
    add foreign key (tenant_id, confirmed_by) references members(tenant_id, id);
create index vuln_statements_confirmed_by on vuln_statements (tenant_id, confirmed_by) where confirmed_by is not null;

-- Da quando si sa che un problema è usato in attacchi: la scadenza corta parte da lì, non dalla prima rilevazione.
alter table findings add column kev_since timestamptz;
create function findings_kev_since() returns trigger language plpgsql as $$
begin
    if new.kev and (tg_op = 'INSERT' or not old.kev) then
        new.kev_since := coalesce(new.kev_since, now());
    elsif not new.kev then
        new.kev_since := null;
    end if;
    return new;
end $$;
create trigger findings_kev_since before insert or update of kev on findings for each row execute function findings_kev_since();

-- Un falso positivo che aspetta la seconda persona. decided_at vuoto: aspetta ancora.
create table false_positive_requests (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    finding_id uuid not null,
    note text not null check (length(note) between 1 and 2000),
    requested_by uuid,
    requested_at timestamptz not null,
    decided_by uuid,
    decided_at timestamptz,
    accepted boolean,
    decision_note text not null default '' check (length(decision_note) <= 2000),
    primary key (tenant_id, id),
    foreign key (tenant_id, finding_id) references findings(tenant_id, id) on delete cascade,
    foreign key (tenant_id, requested_by) references members(tenant_id, id),
    foreign key (tenant_id, decided_by) references members(tenant_id, id),
    check ((decided_at is null) = (accepted is null))
);
create unique index false_positive_requests_open on false_positive_requests (tenant_id, finding_id) where decided_at is null;
create index false_positive_requests_finding on false_positive_requests (tenant_id, finding_id);
create index false_positive_requests_requested_by on false_positive_requests (tenant_id, requested_by);
create index false_positive_requests_decided_by on false_positive_requests (tenant_id, decided_by);
select enable_tenant_rls('false_positive_requests');
grant select, insert, update, delete on false_positive_requests to mytrack_app;

-- Serve una seconda persona per dire che un problema con questa gravità non conta, dichiarato in questo momento?
create function second_person_needed(p_severity text, p_kev boolean, p_declared timestamptz) returns boolean language sql stable as $$
    select coalesce((select p_declared >= coalesce(v.second_person_since, '-infinity') and case v.second_person
        when 'critical' then p_kev or p_severity = 'critical'
        when 'high' then p_kev or p_severity in ('critical', 'high')
        else false end from vuln_policy v where v.tenant_id = app_tenant()), false)
$$;

drop function vuln_best_statement(text, text[], text, uuid, date);
create function vuln_best_statement(p_cve text, p_aliases text[], p_package text, p_app uuid, p_today date)
returns table(id uuid, status text, number integer, justification text, created_by uuid, created_at timestamptz, confirmed_at timestamptz) language sql stable as $$
  select st.id, st.status, st.number, st.justification, st.created_by, st.created_at, st.confirmed_at
  from vuln_statements st
  where st.revoked_at is null and st.until >= p_today
    and (st.cve = p_cve or st.cve = any(coalesce(p_aliases, '{}')))
    and (st.package is null or lower(st.package) = lower(coalesce(p_package, '')))
    and (st.application_id is null or st.application_id = p_app)
  order by (st.application_id is not null) desc, (st.package is not null) desc, st.created_at desc, st.number desc
  limit 1
$$;

-- Entro quando va corretto ogni problema aperto, con queste regole (quelle salvate o una proposta da provare). Vale la
-- prima fra la data della tabella dei giorni, contata dalla prima rilevazione, e quella dei problemi già usati in
-- attacchi, contata da quando si sa. È esposto anche un servizio con un'installazione su Internet.
-- vuln_key è la chiave con cui si contano i rilievi: la stessa CVE in più pacchetti di un servizio conta una volta.
create function vuln_deadlines(p_matrix jsonb, p_dora_percent integer, p_exposed_percent integer, p_exposure_field text, p_exposure_values text[],
    p_exploited_days integer, p_service uuid)
returns table(finding_id uuid, vuln_key bigint, severity text, criticality text, owner_team_id uuid, due_at timestamptz, days integer) language sql stable as $$
    with facts as (
        select f.id, f.severity, coalesce(a.criticality, 'none') as crit, a.owner_team_id, f.first_seen, coalesce(f.kev_since, f.first_seen) as kev_since,
            case when f.category = 'vulnerability' and f.cve <> ''
                then hashtextextended(coalesce(f.service_id, f.application_element_id)::text || '|' || f.cve, 0) else hashtextextended(f.id::text, 0) end as vuln_key,
            nullif(p_matrix -> f.severity ->> coalesce(a.criticality, 'none'), '')::numeric
                * (case when coalesce(a.supports_critical_function, false) then p_dora_percent::numeric / 100 else 1 end) as base,
            case when f.kev then p_exploited_days::numeric end as kev_base,
            case when (p_exposure_field <> '' and lower(coalesce(ae.fields ->> p_exposure_field, '')) = any(p_exposure_values))
                or exists (select 1 from installations i where i.tenant_id = f.tenant_id and i.service_id = f.service_id and i.exposure = 'internet' and i.retired_at is null)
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
