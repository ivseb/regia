-- regia:out-of-order
-- La scadenza di una campagna segue la chiave della sua fase anche quando la fase cambia chiave
-- (la 0483 porta le fasi delle campagne ai codici inglesi). Senza «on update cascade» la 0483 si
-- ferma sulle organizzazioni che hanno campagne con scadenze. Sta prima della 0483 apposta: il
-- motore applica le migrazioni mancanti nel loro ordine anche dove le successive ci sono già.
alter table demand_campaign_deadlines
  drop constraint demand_campaign_deadlines_tenant_id_campaign_id_phase_key_fkey,
  add constraint demand_campaign_deadlines_tenant_id_campaign_id_phase_key_fkey
    foreign key (tenant_id, campaign_id, phase_key)
    references demand_campaign_phases (tenant_id, campaign_id, key)
    on update cascade on delete cascade;
