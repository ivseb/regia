-- Le prove conservano la versione e le impronte dichiarate. Una nuova
-- valutazione o deroga non riscrive quella precedente.
create table artifact_proofs (
 tenant_id uuid not null, id uuid not null default gen_random_uuid(),
 service_id uuid not null, version text not null, digest text not null, commit_ref text not null,
 kind text not null check(kind in ('test','quality','security','sbom','deployment','api')),
 source text not null, reference text not null, outcome text not null check(outcome in ('passed','warning','failed')),
 phase text not null default '', rule_version text not null default '', spec_hash text not null default '',
 details text[] not null default '{}', author_id uuid, observed_at timestamptz not null, recorded_at timestamptz not null default now(),
 primary key(tenant_id,id),
 foreign key (tenant_id,service_id) references services(tenant_id,id) on delete cascade,
 foreign key (tenant_id,author_id) references members(tenant_id,id) on delete set null (author_id)
);
create index artifact_proofs_version on artifact_proofs(tenant_id,service_id,version,recorded_at desc);
select enable_tenant_rls('artifact_proofs');
create table artifact_api_exceptions (
 tenant_id uuid not null, id uuid not null default gen_random_uuid(), proof_id uuid not null, reason text not null,
 owner_id uuid, valid_until timestamptz not null, decided_by uuid, decided_at timestamptz not null default now(),
 primary key(tenant_id,id),
 foreign key (tenant_id,proof_id) references artifact_proofs(tenant_id,id) on delete cascade,
 foreign key (tenant_id,owner_id) references members(tenant_id,id) on delete set null (owner_id),
 foreign key (tenant_id,decided_by) references members(tenant_id,id) on delete set null (decided_by)
);
create index artifact_api_exceptions_proof on artifact_api_exceptions(tenant_id,proof_id,decided_at desc);
select enable_tenant_rls('artifact_api_exceptions');
