-- Rilascio dichiarato a mano (docs/rilasci.md, «Registrare a mano un rilascio pianificato»): dove non c'è una
-- pipeline, il release manager registra che la versione pianificata è uscita. Il rilascio passa dalla stessa
-- strada della pipeline (ingest, aggancio al piano, gate di produzione) e resta segnato: chi l'ha dichiarato,
-- quando e perché. Le colonne sono vuote per i rilasci arrivati da una pipeline.
alter table releases add column manual_by uuid;
alter table releases add column manual_at timestamptz;
alter table releases add column manual_reason text;
alter table releases add constraint releases_manual_by_fk
  foreign key (tenant_id, manual_by) references members (tenant_id, id) on delete set null (manual_by);
create index on releases (tenant_id, manual_by) where manual_by is not null;
