-- Un nuovo tentativo riparte dal perimetro originale, senza ereditare l'epic,
-- le ore o l'accettazione dell'area. impact_id resta il legame operativo (unico).
alter table ext_work_package
  add column restart_impact_id uuid,
  add foreign key (tenant_id, restart_impact_id) references elements (tenant_id, id) on delete set null (restart_impact_id),
  add constraint ext_work_package_one_origin check (impact_id is null or restart_impact_id is null);

create unique index ext_work_package_restart_uq
  on ext_work_package (tenant_id, project_id, restart_impact_id) where restart_impact_id is not null;
