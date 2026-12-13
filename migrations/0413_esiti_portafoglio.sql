alter table portfolio_scenarios add column simulation jsonb;
-- Piano di misurazione dell'investimento e osservazioni immutabili ai controlli successivi.
create table value_plans(
 tenant_id uuid not null references tenants(id) on delete cascade, request_id uuid not null,
 metric text not null,unit text not null,source text not null, baseline numeric not null,target numeric not null,
 owner_id uuid not null, start_on date, origin text not null, revision int not null default 1,
 primary key(tenant_id,request_id),
 foreign key(tenant_id,request_id) references elements(tenant_id,id) on delete cascade,
 foreign key(tenant_id,owner_id) references members(tenant_id,id)
);
create index value_owner on value_plans(tenant_id,owner_id);
select enable_tenant_rls('value_plans');
create table value_observations(
 tenant_id uuid not null, request_id uuid not null,
 checkpoint int not null check(checkpoint in(30,60,90)), actual numeric not null,
 evidence text not null,decision text not null default '', decided_by uuid, decided_at timestamptz, author_id uuid not null,created_at timestamptz not null default now(),
 primary key(tenant_id,request_id,checkpoint),
 foreign key(tenant_id,request_id) references value_plans(tenant_id,request_id) on delete cascade,
 foreign key(tenant_id,decided_by) references members(tenant_id,id),
 foreign key(tenant_id,author_id) references members(tenant_id,id)
);
select enable_tenant_rls('value_observations');

-- Prima evidenza di arrivo di un change collegato. Non implica il completamento dell'intero progetto.
create view first_production with (security_invoker = true) as
 select c.tenant_id,c.request_element_id as request_id,min(a.arrived_at at time zone 'UTC')::date as first_day
 from changes c join releases r on r.tenant_id=c.tenant_id and r.change_id=c.id and r.withdrawn_reason is null
 join release_arrivals a on a.tenant_id=r.tenant_id and a.release_id=r.id
 join environments e on e.id=a.environment_id and e.tenant_id=a.tenant_id and e.is_production
 where c.request_element_id is not null
 group by c.tenant_id,c.request_element_id;
grant select on first_production to mytrack_app;
