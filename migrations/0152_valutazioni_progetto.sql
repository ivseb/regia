-- Valutazioni sul progetto e sul work package (docs/sviluppo/valutazioni-progetto.md).
--
-- 1. I tipi di valutazione hanno due ambiti in più: «project» (il progetto nell'insieme) e
--    «work_package» (una per work package, cioè per l'applicazione che tocca).
alter table review_types drop constraint review_types_scope_check;
alter table review_types add constraint review_types_scope_check
  check (scope in ('request','impact','project','work_package'));

-- 2. Una valutazione sta su una richiesta (e sull'impatto) oppure su un progetto (e sul work
--    package). Le colonne della richiesta restano quelle di sempre: chi le legge non vede le
--    valutazioni del progetto, che hanno request_id nullo.
alter table ext_review alter column request_id drop not null;
alter table ext_review add column project_id uuid;
alter table ext_review add column work_package_id uuid;
alter table ext_review add constraint ext_review_project_fk
  foreign key (tenant_id, project_id) references elements (tenant_id, id) on delete cascade;
alter table ext_review add constraint ext_review_work_package_fk
  foreign key (tenant_id, work_package_id) references elements (tenant_id, id) on delete cascade;
alter table ext_review add constraint ext_review_subject_ck check (
  (request_id is not null and project_id is null and work_package_id is null)
  or (request_id is null and impact_id is null and project_id is not null));
create index on ext_review (tenant_id, project_id) where project_id is not null;
create index on ext_review (tenant_id, work_package_id) where work_package_id is not null;

-- 3. Una sola valutazione attiva per tipo e oggetto: impatto o richiesta, work package o progetto.
drop index ext_review_active_uq;
create unique index ext_review_active_uq on ext_review (tenant_id, review_type_id, coalesce(impact_id, work_package_id, request_id, project_id))
  where superseded_by is null and stage <> 'cancelled';
