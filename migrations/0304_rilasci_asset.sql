-- Il rilascio di un asset: più applicazioni che escono insieme, con un solo change e una sola data
-- (devsecops/assetplans.go, docs/rilasci.md). Ogni applicazione che esce resta un rilascio pianificato
-- (release_plans), agganciato dalla pipeline come prima. Qui c'è ciò che le tiene insieme e ciò che è rimasto fuori.
create table asset_releases (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  asset_id uuid not null,
  change_id uuid not null,
  environment text not null check (length(environment) between 1 and 60),
  planned_for date,
  note text not null default '' check (length(note) <= 2000),
  -- Le applicazioni e i servizi dell'asset lasciati fuori di proposito.
  excluded uuid[] not null default '{}',
  created_by uuid,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  cancelled_by uuid,
  cancelled_at timestamptz,
  cancel_reason text,
  primary key (tenant_id, id),
  foreign key (tenant_id, asset_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, change_id) references changes (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, cancelled_by) references members (tenant_id, id) on delete set null (cancelled_by)
);
create index on asset_releases (tenant_id, asset_id);
create index on asset_releases (tenant_id, change_id);
create index on asset_releases (tenant_id, created_by);
create index on asset_releases (tenant_id, cancelled_by);
select enable_tenant_rls('asset_releases');

alter table release_plans add column asset_release_id uuid;
alter table release_plans add constraint release_plans_asset_release_fk
  foreign key (tenant_id, asset_release_id) references asset_releases (tenant_id, id) on delete set null (asset_release_id);
create index on release_plans (tenant_id, asset_release_id);
