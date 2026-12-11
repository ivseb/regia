-- Rilascio registrato a mano per errore (docs/rilasci.md): chi gestisce i rilasci può annullare la registrazione,
-- con un motivo. Il rilascio resta in archivio (withdrawn_at, già usato dalla pipeline per le versioni ritirate)
-- ma segnato con chi l'ha annullato e perché; il piano torna «pianificato». Le colonne sono vuote per i rilasci
-- ritirati dalla pipeline.
alter table releases add column withdrawn_by uuid;
alter table releases add column withdrawn_reason text;
alter table releases add constraint releases_withdrawn_by_fk
  foreign key (tenant_id, withdrawn_by) references members (tenant_id, id) on delete set null (withdrawn_by);
create index on releases (tenant_id, withdrawn_by) where withdrawn_by is not null;
