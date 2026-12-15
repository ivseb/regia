-- Ogni passaggio conserva il titolare scelto al momento della decisione.
create table cve_handoffs (
 tenant_id uuid not null,
 finding_id uuid not null,
 revision integer not null check (revision>0),
 owner_id uuid, backup_id uuid,
 ticket text not null, change_ref text not null, next_action text not null,
 decided_by uuid, decided_at timestamptz not null default now(),
 check (owner_id <> backup_id),
 primary key (tenant_id,finding_id,revision),
 foreign key(tenant_id,finding_id) references findings(tenant_id,id) on delete cascade,
 foreign key(tenant_id,owner_id) references members(tenant_id,id) on delete set null (owner_id),
 foreign key(tenant_id,backup_id) references members(tenant_id,id) on delete set null (backup_id),
 foreign key(tenant_id,decided_by) references members(tenant_id,id) on delete set null (decided_by)
);
select enable_tenant_rls('cve_handoffs');
