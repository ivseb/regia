-- Registro delle ricevute, senza payload, credenziali o dati dei report.
create table cve_receipts (
 tenant_id uuid not null references tenants(id) on delete cascade,
 id uuid not null default gen_random_uuid(),
 service_id uuid not null, source text not null, kind text not null, event_id text not null,
 occurred_at timestamptz, received_at timestamptz not null default now(),
 last_received_at timestamptz not null default now(), attempts int not null default 1,
 result_id text not null, sha256 text not null,
 primary key(tenant_id,id),
 unique(tenant_id,service_id,source,kind,event_id)
);
create index cve_receipt_timeline on cve_receipts(tenant_id,occurred_at,last_received_at);
select enable_tenant_rls('cve_receipts');

alter table cve_interruptions add column reconciliation jsonb, add column checked_by uuid,
 add foreign key(tenant_id,checked_by) references members(tenant_id,id) on delete set null (checked_by);
