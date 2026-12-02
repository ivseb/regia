-- Riassegnare un passo di approvazione fermo (configurazione delegata, seconda ondata).
-- Chi amministra l'iter sposta un passo ancora aperto (lo sponsor è uscito, l'organo non si
-- riunisce…) su una persona precisa. Il passo ricorda l'ultima riassegnazione: chi lo aveva prima,
-- scritto come lo si leggeva («Sponsor · Anna Neri», il nome dell'organo, l'elenco dell'insieme),
-- perché gli approvatori di prima possono poi cambiare o sparire; chi l'ha riassegnato, quando e
-- perché. Le riassegnazioni precedenti restano nella storia della richiesta e nell'audit.

alter table approval_steps add column reassigned_from text;
alter table approval_steps add column reassigned_by uuid;
alter table approval_steps add column reassigned_at timestamptz;
alter table approval_steps add column reassign_reason text;
alter table approval_steps add constraint approval_steps_reassigned_by_fk
  foreign key (tenant_id, reassigned_by) references members (tenant_id, id) on delete set null (reassigned_by);
alter table approval_steps add constraint approval_steps_reassign_complete check (
  reassigned_at is null or (reassigned_from is not null and reassign_reason is not null));
create index on approval_steps (tenant_id, reassigned_by);
