-- Un riesame conserva le impronte delle singole sezioni e la versione vista.
-- Il contenuto rimane nelle fonti con le autorizzazioni correnti.
create table cab_reviews (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  change_id uuid not null,
  member_id uuid,
  meeting_id uuid,
  version text not null,
  sections jsonb not null,
  reviewed_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, change_id) references changes(tenant_id,id) on delete cascade,
  foreign key (tenant_id, member_id) references members(tenant_id,id) on delete set null (member_id),
  foreign key (tenant_id, meeting_id) references meetings(tenant_id,id) on delete set null (meeting_id)
);
select enable_tenant_rls('cab_reviews');
create index cab_reviews_lookup on cab_reviews (tenant_id, change_id, member_id, reviewed_at desc);
