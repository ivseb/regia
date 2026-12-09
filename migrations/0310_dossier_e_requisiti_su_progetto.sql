-- Il dossier (un dato dichiarato una volta, usato da più questionari) e i requisiti sul progetto.
--
-- 1. «Da rivedere»: se un dato usato da una valutazione conclusa cambia, la valutazione si marca
--    (non si riapre da sola). revisit_reason è l'elenco dei campi cambiati, con il prima e il dopo.
alter table ext_review
  add column revisit_at timestamptz,
  add column revisit_reason jsonb not null default '[]',
  add column revisit_cleared_at timestamptz,
  add column revisit_cleared_by uuid,
  add column revisit_cleared_note text not null default '';
alter table ext_review add constraint ext_review_revisit_cleared_by_fk
  foreign key (tenant_id, revisit_cleared_by) references members (tenant_id, id) on delete set null (revisit_cleared_by);
create index on ext_review (tenant_id, revisit_cleared_by);
create index ext_review_revisit_idx on ext_review (tenant_id, revisit_at) where revisit_at is not null;

-- 2. Le regole di derivazione possono accendere voci di un catalogo per riferimento (kind «catalog»):
--    durante la compilazione restano proposte della valutazione, alla conclusione diventano requisiti.
create table review_catalog_proposals (
  tenant_id uuid not null,
  review_id uuid not null,
  rule_key text not null,
  catalog_key text not null,
  baselines text[] not null default '{}',
  items text[] not null default '{}',
  created_at timestamptz not null default now(),
  primary key (tenant_id, review_id, rule_key),
  foreign key (tenant_id, review_id) references elements (tenant_id, id) on delete cascade
);
select enable_tenant_rls('review_catalog_proposals');

-- 3. I requisiti stanno anche sul progetto e sui suoi work package. Un requisito di progetto ha
--    project_id (e request_id se il progetto nasce da una richiesta), uno di work package ha anche
--    work_package_id. Le celle della matrice puntano al work package.
alter table ext_requirement alter column request_id drop not null;
alter table ext_requirement
  add column project_id uuid,
  add column work_package_id uuid;
alter table ext_requirement add constraint ext_requirement_project_fk
  foreign key (tenant_id, project_id) references elements (tenant_id, id) on delete cascade;
alter table ext_requirement add constraint ext_requirement_work_package_fk
  foreign key (tenant_id, work_package_id) references elements (tenant_id, id) on delete cascade;
alter table ext_requirement add constraint ext_requirement_subject_ck check (request_id is not null or project_id is not null);
alter table ext_requirement drop constraint ext_requirement_scope;
alter table ext_requirement add constraint ext_requirement_scope
  check ((scope = 'project') = (impact_id is null and work_package_id is null));
create index on ext_requirement (tenant_id, project_id) where project_id is not null;
create index on ext_requirement (tenant_id, work_package_id) where work_package_id is not null;
drop index ext_requirement_catalog_uq;
create unique index ext_requirement_catalog_uq on ext_requirement
  (tenant_id, coalesce(work_package_id, impact_id, project_id, request_id), catalog_key, catalog_item_key)
  where origin = 'catalog';

alter table applicability alter column request_id drop not null;
alter table applicability add column project_id uuid;
alter table applicability add constraint applicability_project_fk
  foreign key (tenant_id, project_id) references elements (tenant_id, id) on delete cascade;
alter table applicability drop constraint applicability_cell;
alter table applicability add constraint applicability_cell check (requirement_element_id is null
  or (target_element_id is not null and (request_id is not null or project_id is not null) and progress is not null));
create index applicability_project_idx on applicability (tenant_id, project_id) where project_id is not null and requirement_element_id is not null;

-- 4. Le deroghe seguono i requisiti: una deroga su un requisito di progetto o di work package, senza
--    richiesta d'origine, ha il progetto al posto della richiesta (lo sponsor si cerca lì).
alter table ext_exception alter column request_id drop not null;
alter table ext_exception add column project_id uuid;
alter table ext_exception add constraint ext_exception_project_fk
  foreign key (tenant_id, project_id) references elements (tenant_id, id) on delete cascade;
alter table ext_exception add constraint ext_exception_subject_ck check (request_id is not null or project_id is not null);
create index on ext_exception (tenant_id, project_id) where project_id is not null;
