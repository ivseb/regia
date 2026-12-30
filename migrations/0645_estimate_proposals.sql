-- Chi verifica la stima di una richiesta può non essere d'accordo: propone la sua, con il perché, e decide chi segue la
-- richiesta. Una proposta per richiesta, legata agli importi che la persona ha letto: se la stima cambia, non vale più. Se
-- chi decide tiene la stima com'è, la risposta resta scritta.
create table request_estimate_proposals (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    element_id uuid not null,
    low_cents bigint check (low_cents >= 0),
    high_cents bigint not null check (high_cents > 0),
    base_low_cents bigint,
    base_high_cents bigint,
    reason text not null check (length(reason) between 1 and 1000),
    proposed_by uuid not null,
    proposed_at timestamptz not null default now(),
    declined_reason text check (length(declined_reason) between 1 and 1000),
    declined_by uuid,
    declined_at timestamptz,
    check (low_cents is null or low_cents <= high_cents),
    check ((declined_reason is null) = (declined_at is null) and (declined_by is null) = (declined_at is null)),
    primary key (tenant_id, element_id),
    foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade,
    foreign key (tenant_id, proposed_by) references members(tenant_id, id),
    foreign key (tenant_id, declined_by) references members(tenant_id, id)
);
create index request_estimate_proposals_by on request_estimate_proposals (tenant_id, proposed_by);
create index request_estimate_proposals_declined on request_estimate_proposals (tenant_id, declined_by) where declined_by is not null;
select enable_tenant_rls('request_estimate_proposals');
grant select, insert, update, delete on request_estimate_proposals to mytrack_app;
