-- Il piano è distinto dalle prove di inclusione, che valgono per una precisa versione.
alter table release_plans add column scope_frozen_at timestamptz, add column display_name text not null default '' check (length(display_name)<=160);
alter table releases add column included_keys text[];
alter table release_manual_items add column baseline boolean not null default false;
create index release_manual_items_active_element on release_manual_items(tenant_id,element_id,plan_id) where removed_at is null;
create table release_attestations (
 tenant_id uuid not null references tenants(id) on delete cascade,
 release_id uuid not null, element_id uuid not null, payload_hash text not null,
 author uuid not null, reason text not null check(length(reason) between 1 and 1000), at timestamptz not null default now(),
 primary key (tenant_id,release_id,element_id,payload_hash),
 foreign key(tenant_id,release_id) references releases(tenant_id,id) on delete cascade,
 foreign key(tenant_id,element_id) references elements(tenant_id,id) on delete cascade,
 foreign key(tenant_id,author) references members(tenant_id,id)
);
select enable_tenant_rls('release_attestations');
