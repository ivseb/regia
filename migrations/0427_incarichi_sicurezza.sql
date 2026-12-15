-- Un incarico nominale concede esclusivamente il testo esplicitamente preparato.
-- Nessuna riga in supplier_assignments, nessun accesso all'applicazione o al change.
create table supplier_security_work (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  test_id uuid not null,
  change_id uuid not null,
  supplier_id uuid not null,
  recipient_id uuid not null,
  scope text not null check (length(btrim(scope)) between 1 and 2000),
  materials text not null default '' check (length(materials) <= 10000),
  created_by uuid not null,
  created_at timestamptz not null default now(),
  expires_at timestamptz not null,
  taken_at timestamptz,
  report text check (length(btrim(report)) between 1 and 30000),
  submitted_at timestamptz,
  approved_at timestamptz,
  approved_by uuid,
  revoked_at timestamptz,
  revoked_by uuid,
  primary key (tenant_id, id),
  foreign key (tenant_id, test_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, change_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, supplier_id) references suppliers (tenant_id, id),
  foreign key (tenant_id, recipient_id) references members (tenant_id, id),
  foreign key (tenant_id, created_by) references members (tenant_id, id),
  foreign key (tenant_id, approved_by) references members (tenant_id, id),
  foreign key (tenant_id, revoked_by) references members (tenant_id, id),
  check (expires_at > created_at and expires_at <= created_at + interval '366 days'),
  check (taken_at is null or (taken_at >= created_at and taken_at < expires_at)),
  check ((report is null) = (submitted_at is null)),
  check (submitted_at is null or (taken_at is not null and submitted_at >= taken_at and submitted_at < expires_at)),
  check ((approved_at is null) = (approved_by is null)),
  check ((revoked_at is null) = (revoked_by is null)),
  check (approved_at is null or (submitted_at is not null and revoked_at is null and approved_by <> recipient_id))
);
create index on supplier_security_work (tenant_id, test_id);
create index on supplier_security_work (tenant_id, change_id);
create index on supplier_security_work (tenant_id, recipient_id, expires_at) where revoked_at is null and approved_at is null;
select enable_tenant_rls('supplier_security_work');
