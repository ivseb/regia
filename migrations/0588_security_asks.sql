-- Ciò che la sicurezza chiede a chi risponde di un'applicazione, e la risposta: correggere un problema già usato in
-- attacchi, spiegare una versione uscita senza il via libera, chiarire una deroga, collegare un controllo mancante.
-- closed_at dice che la sicurezza ha visto e non aspetta altro; per una versione può esserci anche senza domanda.
create table security_asks (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    kind text not null check (kind in ('exploited', 'release', 'waiver', 'control')),
    application_id uuid not null,
    deployment_id uuid,
    exception_id uuid,
    message text not null default '' check (length(message) <= 2000),
    asked_by uuid,
    asked_at timestamptz,
    reminded_at timestamptz,
    answer text not null default '' check (length(answer) <= 2000),
    answered_by uuid,
    answered_at timestamptz,
    closed_by uuid,
    closed_at timestamptz,
    close_note text not null default '' check (length(close_note) <= 2000),
    primary key (tenant_id, id),
    foreign key (tenant_id, application_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, deployment_id) references deployments(tenant_id, id) on delete cascade,
    foreign key (tenant_id, exception_id) references vuln_exceptions(tenant_id, id) on delete cascade,
    foreign key (tenant_id, asked_by) references members(tenant_id, id),
    foreign key (tenant_id, answered_by) references members(tenant_id, id),
    foreign key (tenant_id, closed_by) references members(tenant_id, id),
    check ((kind = 'release') = (deployment_id is not null)),
    check ((kind = 'waiver') = (exception_id is not null)),
    check (asked_at is not null or closed_at is not null),
    check ((answered_at is null) = (answer = ''))
);
-- Una sola domanda aperta per la stessa cosa: chiedere di nuovo è un sollecito, non un'altra riga.
create unique index security_asks_open on security_asks (tenant_id, kind, application_id,
    coalesce(deployment_id, exception_id, '00000000-0000-0000-0000-000000000000'::uuid)) where closed_at is null and answered_at is null;
create index security_asks_application on security_asks (tenant_id, application_id);
create index security_asks_deployment on security_asks (tenant_id, deployment_id) where deployment_id is not null;
create index security_asks_exception on security_asks (tenant_id, exception_id) where exception_id is not null;
create index security_asks_asked_by on security_asks (tenant_id, asked_by);
create index security_asks_answered_by on security_asks (tenant_id, answered_by);
create index security_asks_closed_by on security_asks (tenant_id, closed_by);
select enable_tenant_rls('security_asks');
grant select, insert, update, delete on security_asks to mytrack_app;

-- Chi riceve ogni mese il report della sicurezza, con i filtri scelti. sent_for è il mese dell'ultimo avviso.
create table security_report_subscriptions (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    member_id uuid not null,
    query text not null default '' check (length(query) <= 1000),
    sent_for date not null,
    created_at timestamptz not null default now(),
    primary key (tenant_id, member_id),
    foreign key (tenant_id, member_id) references members(tenant_id, id) on delete cascade
);
select enable_tenant_rls('security_report_subscriptions');
grant select, insert, update, delete on security_report_subscriptions to mytrack_app;
