-- Codici inglesi nei processi di partenza: chiavi dei cancelli, delle regole e dei controlli, tipi di
-- valutazione aperti dalle regole, valori dei fatti nelle condizioni (criticità, classificazione dei dati,
-- trattamento ed efficacia), e la variante correttiva del progetto. Le stringhe dei processi di partenza
-- e delle regole aggiunte dai pacchetti di valutazione si traducono per corrispondenza esatta; i tipi di
-- valutazione si traducono anche nelle regole scritte dall'organizzazione. Si aggiornano anche le
-- esecuzioni già registrate delle regole e la regola che ha aperto ogni valutazione.

-- Ambito («proc:<processo>» o «patch» per le regole dei pacchetti), proprietà JSON, prima, dopo.
drop table if exists pg_temp.rp_str;
create temporary table rp_str (scope text, prop text, it text, en text not null, primary key (scope, prop, it)) on commit drop;
insert into rp_str (scope, prop, it, en) values
  ('patch', 'gate', 'valutazioni', 'assessments'),
  ('patch', 'key', 'reg_ai_nascita', 'reg_ai_at_creation'),
  ('patch', 'key', 'reg_coinvolgimento_da', 'reg_da_involvement'),
  ('patch', 'key', 'reg_conformita', 'reg_compliance'),
  ('patch', 'key', 'reg_conformita_nascita', 'reg_compliance_at_creation'),
  ('patch', 'key', 'reg_correttivo_sicurezza', 'reg_corrective_security'),
  ('patch', 'key', 'reg_dimensione', 'reg_size'),
  ('patch', 'key', 'reg_infrastruttura', 'reg_infrastructure'),
  ('patch', 'key', 'reg_privacy_nascita', 'reg_privacy_at_creation'),
  ('patch', 'key', 'reg_sicurezza', 'reg_security'),
  ('patch', 'key', 'valutazione_architettura', 'architecture_assessment'),
  ('patch', 'key', 'valutazione_architettura_wp', 'architecture_assessment_wp'),
  ('patch', 'key', 'valutazione_compliance', 'compliance_assessment'),
  ('patch', 'key', 'valutazione_compliance_progetto', 'project_compliance_assessment'),
  ('patch', 'key', 'valutazione_privacy', 'privacy_assessment'),
  ('patch', 'key', 'valutazione_privacy_wp', 'privacy_assessment_wp'),
  ('patch', 'key', 'valutazione_sicurezza', 'security_assessment'),
  ('patch', 'key', 'valutazione_sicurezza_wp', 'security_assessment_wp'),
  ('patch', 'key', 'valutazioni', 'assessments'),
  ('patch', 'key', 'valutazioni_richiesta', 'request_assessments'),
  ('patch', 'on', 'change:dati_personali', 'change:personal_data'),
  ('patch', 'on', 'change:funzione_critica_progetto', 'change:project_critical_function'),
  ('patch', 'on', 'change:metodologia', 'change:methodology'),
  ('patch', 'on', 'change:usa_ai', 'change:uses_ai'),
  ('patch', 'on', 'review:dimensione_progetto', 'review:project_size'),
  ('patch', 'ref', 'checklist_infrastruttura', 'infrastructure_checklist'),
  ('patch', 'ref', 'coinvolgimento_da', 'da_involvement'),
  ('patch', 'ref', 'dimensione_progetto', 'project_size'),
  ('patch', 'ref', 'dpia_applicazione', 'application_dpia'),
  ('patch', 'ref', 'dpia_preliminare', 'preliminary_dpia'),
  ('patch', 'ref', 'parere_compliance', 'compliance_opinion'),
  ('patch', 'ref', 'parere_compliance_progetto', 'project_compliance_opinion'),
  ('patch', 'ref', 'privacy_progetto', 'project_privacy'),
  ('patch', 'ref', 'rischi_ai_progetto', 'project_ai_risks'),
  ('patch', 'ref', 'sicurezza_progetto', 'project_security'),
  ('patch', 'when', 'classe_sicurezza: Critica oppure dimensione_progetto: Grande, Media', 'security_class: Critica oppure project_size: Grande, Media'),
  ('patch', 'when', 'criticality: alta, critica', 'criticality: high, critical'),
  ('patch', 'when', 'data_classification: personali, particolari', 'data_classification: personal, special'),
  ('patch', 'when', 'dati_personali: sì', 'personal_data: sì'),
  ('patch', 'when', 'dimensione_progetto: Grande, Media', 'project_size: Grande, Media'),
  ('patch', 'when', 'funzione_critica_progetto: sì', 'project_critical_function: sì'),
  ('patch', 'when', 'max_criticality: alta, critica', 'max_criticality: high, critical'),
  ('patch', 'when', 'metodologia: Correttiva', 'methodology: Correttiva'),
  ('patch', 'when', 'usa_ai: sì', 'uses_ai: sì'),
  ('proc:bia_standard', 'check', 'bia_completa', 'bia_complete'),
  ('proc:bia_standard', 'gates', 'completa', 'complete'),
  ('proc:bia_standard', 'key', 'completa', 'complete'),
  ('proc:control_standard', 'condition', 'effectiveness: efficace, parziale, inefficace', 'effectiveness: effective, partial, ineffective'),
  ('proc:control_standard', 'gates', 'efficacia', 'effectiveness'),
  ('proc:control_standard', 'gates', 'requisiti', 'requirements'),
  ('proc:control_standard', 'gates', 'responsabile', 'owner'),
  ('proc:control_standard', 'key', 'efficacia', 'effectiveness'),
  ('proc:control_standard', 'key', 'requisiti', 'requirements'),
  ('proc:control_standard', 'key', 'responsabile', 'owner'),
  ('proc:control_standard', 'key', 'revisori', 'reviewers'),
  ('proc:impact_standard', 'gates', 'stima', 'estimate'),
  ('proc:impact_standard', 'key', 'stima', 'estimate'),
  ('proc:incident_standard', 'gates', 'notifiche', 'notifications'),
  ('proc:incident_standard', 'key', 'chiusura', 'closure'),
  ('proc:incident_standard', 'key', 'classificazione', 'classification'),
  ('proc:incident_standard', 'key', 'gestione', 'handling'),
  ('proc:incident_standard', 'key', 'notifiche', 'notifications'),
  ('proc:incident_standard', 'key', 'risoluzione', 'resolution'),
  ('proc:project_correttiva', 'gates', 'valutazioni', 'assessments'),
  ('proc:project_correttiva', 'key', 'corr_sicurezza', 'corrective_security'),
  ('proc:project_correttiva', 'key', 'valutazioni', 'assessments'),
  ('proc:project_correttiva', 'ref', 'sicurezza_progetto', 'project_security'),
  ('proc:resilience_test_standard', 'check', 'esito_test', 'test_outcome'),
  ('proc:resilience_test_standard', 'gates', 'esito', 'outcome'),
  ('proc:resilience_test_standard', 'key', 'esito', 'outcome'),
  ('proc:review_standard', 'gates', 'questionario_completo', 'questionnaire_complete'),
  ('proc:review_standard', 'key', 'questionario_completo', 'questionnaire_complete'),
  ('proc:review_standard', 'key', 'stadio_annullata', 'stage_cancelled'),
  ('proc:review_standard', 'key', 'stadio_chiarimenti', 'stage_clarification'),
  ('proc:review_standard', 'key', 'stadio_compilazione', 'stage_compile'),
  ('proc:review_standard', 'key', 'stadio_esame', 'stage_exam'),
  ('proc:review_standard', 'key', 'stadio_invio', 'stage_submitted'),
  ('proc:risk_standard', 'condition', 'treatment: accettare residual_score: presente', 'treatment: accept residual_score: presente'),
  ('proc:risk_standard', 'condition', 'treatment: mitigare, trasferire, evitare treatment_plan: presente treatment_due: presente', 'treatment: mitigate, transfer, avoid treatment_plan: presente treatment_due: presente'),
  ('proc:risk_standard', 'gates', 'accettazione', 'acceptance'),
  ('proc:risk_standard', 'gates', 'piano', 'plan'),
  ('proc:risk_standard', 'gates', 'residuo', 'residual'),
  ('proc:risk_standard', 'gates', 'valutazione_inerente', 'inherent_assessment'),
  ('proc:risk_standard', 'key', 'accettazione', 'acceptance'),
  ('proc:risk_standard', 'key', 'accettazione_approvata', 'acceptance_approved'),
  ('proc:risk_standard', 'key', 'accettazione_richiesta', 'acceptance_requested'),
  ('proc:risk_standard', 'key', 'comitato', 'committee'),
  ('proc:risk_standard', 'key', 'piano', 'plan'),
  ('proc:risk_standard', 'key', 'residuo', 'residual'),
  ('proc:risk_standard', 'key', 'rivalutazione', 'reassessment'),
  ('proc:risk_standard', 'key', 'valutazione_inerente', 'inherent_assessment'),
  ('proc:security_test_standard', 'check', 'sectest_esito', 'sectest_outcome'),
  ('proc:security_test_standard', 'gates', 'esito', 'outcome'),
  ('proc:security_test_standard', 'gates', 'preparazione', 'preparation'),
  ('proc:security_test_standard', 'key', 'esito', 'outcome'),
  ('proc:security_test_standard', 'key', 'preparazione', 'preparation'),
  ('proc:security_test_standard', 'key', 'stadio_annullato', 'stage_cancelled'),
  ('proc:security_test_standard', 'key', 'stadio_concluso', 'stage_concluded'),
  ('proc:security_test_standard', 'key', 'stadio_esecuzione', 'stage_running'),
  ('proc:security_test_standard', 'key', 'stadio_pianificato', 'stage_planned'),
  ('proc:security_test_standard', 'key', 'stadio_preparazione', 'stage_preparing'),
  ('proc:security_test_standard', 'key', 'stadio_richiesto', 'stage_requested');

drop table if exists pg_temp.rp_type;
create temporary table rp_type (it text primary key, en text not null) on commit drop;
insert into rp_type (it, en) values
  ('checklist_infrastruttura', 'infrastructure_checklist'),
  ('coinvolgimento_da', 'da_involvement'),
  ('dimensione_progetto', 'project_size'),
  ('dpia_applicazione', 'application_dpia'),
  ('dpia_preliminare', 'preliminary_dpia'),
  ('parere_compliance', 'compliance_opinion'),
  ('parere_compliance_progetto', 'project_compliance_opinion'),
  ('privacy_progetto', 'project_privacy'),
  ('rischi_ai_progetto', 'project_ai_risks'),
  ('sicurezza_progetto', 'project_security');

-- Una stringa nelle definizioni: prima l'ambito del processo, poi le regole dei pacchetti.
create or replace function pg_temp.rp_one(v text, prop text, scopes text[]) returns text language sql stable as $$
  select coalesce(
    (select en from rp_str where scope = any(scopes) and rp_str.prop = rp_one.prop and it = v order by scope = 'patch' limit 1),
    case
      when prop = 'on' and v like 'review:%' then 'review:' || coalesce((select en from rp_type where it = substr(v, 8)), substr(v, 8))
      else v
    end)
$$;

create or replace function pg_temp.rp_walk(j jsonb, scopes text[], prop text default null) returns jsonb language plpgsql stable as $$
declare
  k text;
  v jsonb;
  out jsonb := '{}';
begin
  if j is null then
    return j;
  end if;
  case jsonb_typeof(j)
  when 'object' then
    for k, v in select * from jsonb_each(j) loop
      if k = 'ref' and j ->> 'kind' = 'open_review' and jsonb_typeof(v) = 'string' then
        v := to_jsonb(coalesce((select en from rp_type where it = v #>> '{}'), pg_temp.rp_one(v #>> '{}', k, scopes)));
      else
        v := pg_temp.rp_walk(v, scopes, k);
      end if;
      out := out || jsonb_build_object(k, v);
    end loop;
    return out;
  when 'array' then
    return coalesce((select jsonb_agg(pg_temp.rp_walk(e, scopes, prop) order by n) from jsonb_array_elements(j) with ordinality t(e, n)), '[]');
  when 'string' then
    if prop is null then
      return j;
    end if;
    return to_jsonb(pg_temp.rp_one(j #>> '{}', prop, scopes));
  else
    return j;
  end case;
end
$$;

-- Gli ambiti di un tipo di elemento: i suoi processi e le regole dei pacchetti.
drop table if exists pg_temp.rp_scope;
create temporary table rp_scope on commit drop as
  select et.id as type_id, array_agg('proc:' || pd.key) || '{patch}'::text[] as scopes
    from element_types et
    left join process_definitions pd on pd.type_id = et.id
   group by et.id;

alter table process_versions disable trigger process_versions_immutable;
update process_versions v set definition = pg_temp.rp_walk(v.definition, array['proc:' || pd.key, 'patch'])
  from process_definitions pd
 where pd.id = v.process_id and v.definition <> pg_temp.rp_walk(v.definition, array['proc:' || pd.key, 'patch']);
alter table process_versions enable trigger process_versions_immutable;

update workflows w set definition = pg_temp.rp_walk(w.definition, s.scopes)
  from element_types et
  join rp_scope s on s.type_id = et.id
 where et.workflow_id = w.id and w.definition <> pg_temp.rp_walk(w.definition, s.scopes);

-- Regole già eseguite e regola che ha aperto la valutazione.
update rule_runs r set rule_key = s.en
  from process_definitions pd, rp_str s
 where pd.id = r.process_id and s.scope in ('proc:' || pd.key, 'patch') and s.prop = 'key' and s.it = r.rule_key;
update ext_review x set opened_by_rule = s.en
  from rp_str s
 where s.prop = 'key' and s.it = x.opened_by_rule
   and (s.scope = 'patch' or s.scope = 'proc:project_correttiva');

-- La variante correttiva del progetto.
update process_definitions p set key = 'project_corrective',
       applies_when = regexp_replace(applies_when, '(^|[[:space:](!-])metodologia([[:space:]]*:)', '\1methodology\2', 'g')
 where p.key = 'project_correttiva'
   and not exists (select 1 from process_definitions q where q.tenant_id = p.tenant_id and q.key = 'project_corrective');
update setup_applied_models a set key = 'project_corrective'
 where a.kind = 'process' and a.key = 'project_correttiva'
   and not exists (select 1 from setup_applied_models q where q.tenant_id = a.tenant_id and q.kind = 'process' and q.key = 'project_corrective');
