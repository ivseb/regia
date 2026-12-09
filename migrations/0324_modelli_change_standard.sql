-- Ondata 3, agente B: il catalogo dei modelli di change standard (tipo di elemento «change_model»).
-- Un change che rispetta un modello approvato dal CAB si autorizza da solo: il modello dice quando
-- (condizione sui fatti del change e della sua applicazione, finestra), fino a quando (scadenza) e
-- quanti change rivedere a campione. Una proposta di revoca, per esempio dopo un incidente, lo
-- sospende finché il CAB non decide.
create table ext_change_model (
  tenant_id uuid not null,
  element_id uuid not null,
  condition text not null default '' check (length(condition) <= 4000),
  window_spec jsonb,
  valid_until date,
  sample_rate int not null default 0 check (sample_rate between 0 and 100),
  revoke_proposed_at timestamptz,
  revoke_reason text check (revoke_reason is null or length(revoke_reason) <= 2000),
  revoke_incident_id uuid,
  revoke_proposed_by uuid,
  primary key (tenant_id, element_id),
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, revoke_incident_id) references elements (tenant_id, id) on delete set null (revoke_incident_id),
  foreign key (tenant_id, revoke_proposed_by) references members (tenant_id, id) on delete set null (revoke_proposed_by),
  constraint ext_change_model_revoke check ((revoke_proposed_at is null) = (revoke_reason is null))
);
create index ext_change_model_incident_idx on ext_change_model (tenant_id, revoke_incident_id) where revoke_incident_id is not null;
create index ext_change_model_proposer_idx on ext_change_model (tenant_id, revoke_proposed_by) where revoke_proposed_by is not null;
select enable_tenant_rls('ext_change_model');
