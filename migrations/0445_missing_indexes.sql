-- Indici sulle chiavi esterne verso members: senza, la cancellazione di una persona (on delete set null)
-- scorre tutta la tabella.
create index artifact_proofs_author on artifact_proofs(tenant_id, author_id) where author_id is not null;
create index artifact_api_exceptions_owner on artifact_api_exceptions(tenant_id, owner_id) where owner_id is not null;
create index artifact_api_exceptions_decided on artifact_api_exceptions(tenant_id, decided_by) where decided_by is not null;
create index cve_interruptions_checked on cve_interruptions(tenant_id, checked_by) where checked_by is not null;

-- Le ricevute delle CVE appartengono a un servizio: spariscono con lui.
delete from cve_receipts r where not exists (select 1 from services s where s.tenant_id = r.tenant_id and s.id = r.service_id);
alter table cve_receipts add constraint cve_receipts_service_fk
  foreign key (tenant_id, service_id) references services (tenant_id, id) on delete cascade;
