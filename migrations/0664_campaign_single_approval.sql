-- Una campagna chiusa si può approvare tutta insieme: una decisione sola vale per i budget di chi è dentro e per il passaggio
-- di fase che altrimenti ognuna chiederebbe per conto suo.
alter table demand_campaigns
    add column approval_request_id uuid,
    add column approve_to text not null default '',
    add column approved_at timestamp with time zone,
    add column approved_by uuid,
    add foreign key (tenant_id, approval_request_id) references approval_requests(tenant_id, id) on delete set null (approval_request_id),
    add foreign key (tenant_id, approved_by) references members(tenant_id, id) on delete set null (approved_by);
comment on column demand_campaigns.approval_request_id is 'L''ultima approvazione chiesta per tutta la campagna; vuota se decide chi la chiude';
comment on column demand_campaigns.approve_to is 'La fase in cui passano le richieste approvate; vuota = restano dove sono';
create index demand_campaigns_approval_request on demand_campaigns (tenant_id, approval_request_id) where approval_request_id is not null;
create index demand_campaigns_approved_by on demand_campaigns (tenant_id, approved_by) where approved_by is not null;

-- Le richieste approvate che non sono potute andare avanti da sole, con il motivo.
create table demand_campaign_leftovers (
    tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
    campaign_id uuid not null,
    element_id uuid not null,
    reason text not null,
    code text not null default '',
    params jsonb,
    primary key (tenant_id, campaign_id, element_id),
    foreign key (tenant_id, campaign_id) references demand_campaigns(tenant_id, id) on delete cascade,
    foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade
);
create index demand_campaign_leftovers_element on demand_campaign_leftovers (tenant_id, element_id);
select enable_tenant_rls('demand_campaign_leftovers');
grant select, insert, update, delete on demand_campaign_leftovers to mytrack_app;

-- L'approvazione di una campagna riguarda molte richieste insieme: non ha un elemento, ha un titolo.
alter table approval_requests
    drop constraint approval_requests_subject_check,
    drop constraint approval_requests_subject_element;
alter table approval_requests
    add constraint approval_requests_subject_check check (subject in ('stage_gate', 'budget', 'budget_transfer', 'change_request', 'assignment', 'exception',
        'kb_document', 'risk_acceptance', 'vuln_exception', 'gate_override', 'timesheet', 'phase_gate', 'change_model', 'test_acceptance', 'value_review', 'campaign')),
    add constraint approval_requests_subject_element check (case
        when subject = 'timesheet' then element_id is null and timesheet_member_id is not null and timesheet_week is not null
        when subject = 'campaign' then element_id is null and title <> ''
        when subject = 'budget_transfer' then element_id is not null or title <> ''
        else element_id is not null end);
