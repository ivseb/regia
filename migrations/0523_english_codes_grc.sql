-- Codici inglesi della conformità (GRC):
--   - chiavi delle regole di applicabilità di partenza (dora_funzioni_critiche → dora_critical_functions,
--     gdpr_dati_personali → gdpr_personal_data), anche nelle applicabilità calcolate, e le loro condizioni
--     di partenza con i tipi di dati inglesi; le condizioni scritte dall'organizzazione restano come sono
--     (il fatto data_classification porta anche le chiavi italiane);
--   - nomi dei campi nella cronologia di controlli ed evidenze (activities, kind 'grc');
--   - date delle automazioni: «at:evidenza.scadenza:N» → «at:evidence.expiry:N»,
--     «at:evidenze.prossima_scadenza:N» → «at:evidence.next_expiry:N» nei processi, nei flussi e nelle
--     proposte in attesa.
-- Si può ripetere.

drop table if exists pg_temp.grc_rule_map;
create temporary table grc_rule_map (it text primary key, en text not null) on commit drop;
insert into grc_rule_map values ('dora_funzioni_critiche', 'dora_critical_functions'), ('gdpr_dati_personali', 'gdpr_personal_data');

-- Una regola con la chiave inglese già presente (aggiunta a mano) tiene la sua: la vecchia resta italiana.
update grc_applicability_rules r set key = m.en
  from grc_rule_map m
 where r.key = m.it
   and not exists (select 1 from grc_applicability_rules o where o.tenant_id = r.tenant_id and o.key = m.en);

update applicability a set rule_key = m.en
  from grc_rule_map m
 where a.rule_key = m.it
   and exists (select 1 from grc_applicability_rules r where r.tenant_id = a.tenant_id and r.key = m.en)
   and not exists (select 1 from grc_applicability_rules r where r.tenant_id = a.tenant_id and r.key = m.it);

update grc_applicability_rules set condition = 'data_classification: personal, special, financial, credentials'
 where condition = 'data_classification: personali, particolari, sanitari, finanziari, credenziali';
update grc_applicability_rules set condition = 'data_classification: personal, special criticality: high, critical'
 where condition = 'data_classification: personali, particolari, sanitari criticality: alta, critica';

update activities a set field_key = m.en
  from (values ('responsabile', 'owner'), ('efficacia', 'effectiveness'), ('requisiti', 'requirements'),
               ('riferimenti_normativi', 'regulatory_references'), ('validata', 'validated'),
               ('collegata', 'linked'), ('corretta', 'corrected'), ('proposta_efficacia', 'effectiveness_proposal')) m(it, en)
 where a.kind = 'grc' and a.field_key = m.it;

create or replace function pg_temp.grc_dates(j jsonb) returns jsonb language sql immutable as $$
  select replace(replace(j::text, '"at:evidenza.scadenza:', '"at:evidence.expiry:'),
                 '"at:evidenze.prossima_scadenza:', '"at:evidence.next_expiry:')::jsonb
$$;

alter table process_versions disable trigger process_versions_immutable;
update process_versions set definition = pg_temp.grc_dates(definition) where definition <> pg_temp.grc_dates(definition);
alter table process_versions enable trigger process_versions_immutable;

update workflows set definition = pg_temp.grc_dates(definition) where definition <> pg_temp.grc_dates(definition);

update config_proposals set payload = pg_temp.grc_dates(payload)
 where status = 'pending' and payload is not null and payload <> pg_temp.grc_dates(payload);
