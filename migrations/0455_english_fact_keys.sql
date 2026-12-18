-- Chiavi inglesi per i fatti delle condizioni («stima_max: >50000» diventa «estimate_max: >50000»,
-- «ruolo.sponsor» diventa «role.sponsor», «prima.importo» diventa «before.amount»). Si riscrivono le
-- condizioni salvate (processi, regole, controlli, politiche, cataloghi, questionari, moduli del portale…),
-- i segnaposto dei modelli che leggono i fatti, i blocchi dei dati per fase e le proposte in attesa.
-- Le chiavi dei campi personalizzati e delle domande dei questionari sono dati dell'organizzazione e
-- restano come sono: dentro un questionario una domanda con la chiave di un fatto vale più del fatto,
-- quindi le sue condizioni non si toccano su quella chiave.

create temporary table fact_key_map (it text primary key, en text not null) on commit drop;
insert into fact_key_map (it, en) values
  ('valutazioni_work_package_obbligatorie_aperte', 'open_mandatory_work_package_assessments'),
  ('valutazioni_progetto_obbligatorie_aperte', 'open_mandatory_project_assessments'),
  ('valutazioni_work_package_non_favorevoli', 'unfavorable_work_package_assessments'),
  ('valutazioni_progetto_non_favorevoli', 'unfavorable_project_assessments'),
  ('documenti_richiesti_non_approvati', 'unapproved_required_documents'),
  ('valutazioni_obbligatorie_aperte', 'open_mandatory_assessments'),
  ('cicli_criteri_non_soddisfatti', 'cycles_criteria_unmet'),
  ('valutazioni_non_favorevoli', 'unfavorable_assessments'),
  ('controlli_mancanti_elenco', 'missing_controls_list'),
  ('sonar_hotspot_da_rivedere', 'sonar_hotspots_to_review'),
  ('applicazione.esposizione', 'application.exposure'),
  ('controlli_pipeline_verdi', 'green_pipeline_controls'),
  ('cve_critiche_produzione', 'production_critical_cves'),
  ('modello_standard_perche', 'standard_model_reason'),
  ('modello_standard_valido', 'standard_model_valid'),
  ('organo.esito_in_ritardo', 'board.outcome_late'),
  ('requisiti_da_verificare', 'requirements_to_verify'),
  ('valutazione.percentuale', 'assessment.percentage'),
  ('valutazioni_da_rivedere', 'assessments_to_review'),
  ('applicazione.criticita', 'application.criticality'),
  ('giorni_riesame_accessi', 'access_review_days'),
  ('revisione_a_posteriori', 'post_review'),
  ('rilievi_critici_aperti', 'open_critical_findings'),
  ('runtime_fuori_supporto', 'runtime_out_of_support'),
  ('servizi_fuori_pipeline', 'services_outside_pipeline'),
  ('sonar_rating_sicurezza', 'sonar_security_rating'),
  ('ultimo_rilascio_giorni', 'last_release_days'),
  ('valutazioni_in_ritardo', 'late_assessments'),
  ('clienti_coinvolti_pct', 'affected_customers_pct'),
  ('impatto_reputazionale', 'reputational_impact'),
  ('rilasci_approvati_90g', 'releases_approved_90d'),
  ('valutazione.punteggio', 'assessment.score'),
  ('vuln_critiche_scadute', 'vuln_critical_overdue'),
  ('accettazione_firmata', 'acceptance_signed'),
  ('checklist_in_ritardo', 'late_checklists'),
  ('classificazione_dati', 'data_classification'),
  ('cve_bloccanti_aperte', 'open_blocking_cves'),
  ('domande_obbligatorie', 'mandatory_questions'),
  ('evidenze_in_scadenza', 'expiring_evidence'),
  ('fine_supporto_giorni', 'end_of_support_days'),
  ('funzione_critica_bia', 'bia_critical_function'),
  ('giorni_alla_scadenza', 'days_to_due'),
  ('milestone_in_ritardo', 'late_milestones'),
  ('requisiti_verificati', 'verified_requirements'),
  ('rpo_richiesto_minuti', 'required_rpo_minutes'),
  ('rto_richiesto_minuti', 'required_rto_minutes'),
  ('scadenza_trattamento', 'treatment_due'),
  ('sonar_analisi_giorni', 'sonar_analysis_days'),
  ('valutazione.polarita', 'assessment.polarity'),
  ('valutazione.proposto', 'assessment.proposed'),
  ('continuita_problemi', 'continuity_issues'),
  ('criteri_soddisfatti', 'criteria_met'),
  ('cve_alte_produzione', 'production_high_cves'),
  ('documenti_richiesti', 'required_documents'),
  ('organo.esito_atteso', 'board.outcome_due'),
  ('osservazione_finita', 'observation_ended'),
  ('requisiti_in_deroga', 'waived_requirements'),
  ('rilievi_alti_aperti', 'open_high_findings'),
  ('rischi_oltre_soglia', 'risks_over_threshold'),
  ('rpo_misurato_minuti', 'measured_rpo_minutes'),
  ('rto_misurato_minuti', 'measured_rto_minutes'),
  ('sonar_gate_superato', 'sonar_gate_passed'),
  ('sonar_vulnerabilita', 'sonar_vulnerabilities'),
  ('test_falliti_aperti', 'open_failed_tests'),
  ('work_package_aperti', 'open_work_packages'),
  ('change_autorizzato', 'change_authorized'),
  ('controlli_mancanti', 'missing_controls'),
  ('dipendenti_diretti', 'direct_dependents'),
  ('frequenza_rilascio', 'release_frequency'),
  ('impatti_da_stimare', 'impacts_to_estimate'),
  ('parti_da_accettare', 'parts_to_accept'),
  ('progetti_annullati', 'canceled_projects'),
  ('pronto_al_rilascio', 'release_ready'),
  ('punteggio_inerente', 'inherent_score'),
  ('rilasci_produzione', 'production_releases'),
  ('rilasci_senza_sbom', 'releases_without_sbom'),
  ('scadenza_contratto', 'contract_end'),
  ('scadenza_normativa', 'regulatory_deadline'),
  ('servizi_rilasciati', 'released_services'),
  ('sonar_duplicazioni', 'sonar_duplications'),
  ('sonar_gate_falliti', 'sonar_gates_failed'),
  ('ultimo_test_giorni', 'last_test_days'),
  ('valutazioni_aperte', 'open_assessments'),
  ('via_autorizzazione', 'via_authorization'),
  ('aderenza_pipeline', 'pipeline_adherence'),
  ('avanzamento_piano', 'plan_progress'),
  ('azioni_correttive', 'corrective_actions'),
  ('clienti_coinvolti', 'affected_customers'),
  ('costo_pianificato', 'planned_cost'),
  ('criteri_secondari', 'secondary_criteria'),
  ('funzioni_critiche', 'critical_functions'),
  ('gate_superati_90g', 'gates_passed_90d'),
  ('impatto_economico', 'financial_impact'),
  ('osservazione_fine', 'observation_end'),
  ('pentest_prenotato', 'pentest_booked'),
  ('piano_trattamento', 'treatment_plan'),
  ('punteggio_residuo', 'residual_score'),
  ('punteggio_rischio', 'risk_score'),
  ('valutazione.esito', 'assessment.outcome'),
  ('budget_approvato', 'approved_budget'),
  ('checklist_aperte', 'open_checklists'),
  ('domande_mancanti', 'missing_questions'),
  ('evidenze_scadute', 'expired_evidence'),
  ('funzione_critica', 'critical_function'),
  ('gate_falliti_90g', 'gates_failed_90d'),
  ('lead_time_giorni', 'lead_time_days'),
  ('letture_mancanti', 'missing_readings'),
  ('livello_inerente', 'inherent_level'),
  ('notifiche_aperte', 'open_notifications'),
  ('piano_continuita', 'continuity_plan'),
  ('progetti_avviati', 'started_projects'),
  ('prossimo_pentest', 'next_pentest'),
  ('requisiti_aperti', 'open_requirements'),
  ('tappe_in_ritardo', 'late_steps'),
  ('tipo_valutazione', 'assessment_type'),
  ('valutazione.tipo', 'assessment.type'),
  ('verifiche_aperte', 'open_verifications'),
  ('vuln_in_scadenza', 'vuln_due_soon'),
  ('classificazione', 'classification'),
  ('criteri_primari', 'primary_criteria'),
  ('data_desiderata', 'desired_date'),
  ('deroghe_scadute', 'expired_waivers'),
  ('elementi_aperti', 'open_items'),
  ('evidenze_valide', 'valid_evidence'),
  ('inizio_previsto', 'planned_start'),
  ('livello_residuo', 'residual_level'),
  ('livello_rischio', 'risk_level'),
  ('pentest_scaduto', 'pentest_overdue'),
  ('progetti_aperti', 'open_projects'),
  ('ratifica_negata', 'ratification_denied'),
  ('revoca_proposta', 'revocation_proposed'),
  ('sonar_copertura', 'sonar_coverage'),
  ('team_valutatori', 'reviewer_teams'),
  ('ultimo_rilascio', 'last_release'),
  ('consumo_budget', 'budget_consumption'),
  ('deroghe_aperte', 'open_waivers'),
  ('dipendenti_max', 'max_dependents'),
  ('giorni_ritardo', 'days_late'),
  ('ore_registrate', 'logged_hours'),
  ('rilievi_aperti', 'open_findings'),
  ('rto_incoerente', 'rto_inconsistent'),
  ('sonar_progetti', 'sonar_projects'),
  ('sostituibilita', 'substitutability'),
  ('vuln_eccezioni', 'vuln_exceptions'),
  ('azioni_aperte', 'open_actions'),
  ('classe_deroga', 'waiver_class'),
  ('criticita_max', 'max_criticality'),
  ('fine_prevista', 'planned_end'),
  ('fornitori_ict', 'ict_suppliers'),
  ('in_produzione', 'in_production'),
  ('modo_consegna', 'delivery_mode'),
  ('sprint_attivi', 'active_sprints'),
  ('accettazione', 'acceptance'),
  ('applicazione', 'application'),
  ('applicazioni', 'applications'),
  ('assegnatario', 'assignee'),
  ('budget_stato', 'budget_status'),
  ('fermo_minuti', 'downtime_minutes'),
  ('figli_aperti', 'open_children'),
  ('obbligatoria', 'mandatory'),
  ('oltre_soglia', 'over_threshold'),
  ('perdita_dati', 'data_loss'),
  ('prescrizioni', 'directives'),
  ('responsabile', 'owner'),
  ('stati_membri', 'member_states'),
  ('verifiche_ko', 'failed_verifications'),
  ('vuln_scadute', 'vuln_overdue'),
  ('autorizzato', 'authorized'),
  ('avanzamento', 'progress'),
  ('bia_critica', 'bia_critical'),
  ('descrizione', 'description'),
  ('epic_aperti', 'open_epics'),
  ('intragruppo', 'intragroup'),
  ('mtpd_minuti', 'mtpd_minutes'),
  ('tipo_deroga', 'waiver_type'),
  ('trattamento', 'treatment'),
  ('valutazioni', 'assessments'),
  ('bia_giorni', 'bia_days'),
  ('condizione', 'condition'),
  ('consuntivo', 'actual'),
  ('dipende_da', 'depends_on'),
  ('dipendenti', 'dependents'),
  ('durata_ore', 'duration_hours'),
  ('fase_piano', 'plan_phase'),
  ('ricorrente', 'recurring'),
  ('rilasciata', 'released'),
  ('rpo_minuti', 'rpo_minutes'),
  ('rto_minuti', 'rto_minutes'),
  ('categoria', 'category'),
  ('contratti', 'contracts'),
  ('controlli', 'controls'),
  ('criticita', 'criticality'),
  ('efficacia', 'effectiveness'),
  ('fornitori', 'suppliers'),
  ('frequenza', 'frequency'),
  ('incidenti', 'incidents'),
  ('normative', 'regulations'),
  ('punteggio', 'score'),
  ('requisiti', 'requirements'),
  ('revisione', 'review'),
  ('richiesta', 'request'),
  ('stima_max', 'estimate_max'),
  ('stima_min', 'estimate_min'),
  ('tipo_test', 'test_type'),
  ('campione', 'sample'),
  ('elementi', 'items'),
  ('giornate', 'person_days'),
  ('mttr_ore', 'mttr_hours'),
  ('progetto', 'project'),
  ('scadenza', 'due_date'),
  ('verifica', 'verification'),
  ('critica', 'critical'),
  ('critico', 'critical'),
  ('gravita', 'severity'),
  ('impatti', 'impacts'),
  ('importo', 'amount'),
  ('modello', 'model'),
  ('origine', 'origin'),
  ('rilasci', 'releases'),
  ('rinnovo', 'renewal'),
  ('rischio', 'risk'),
  ('scaduto', 'overdue'),
  ('servizi', 'services'),
  ('ambito', 'scope'),
  ('codice', 'code'),
  ('inizio', 'start'),
  ('spazio', 'space'),
  ('stadio', 'stage'),
  ('titolo', 'title'),
  ('valuta', 'currency'),
  ('causa', 'cause'),
  ('costo', 'cost'),
  ('esito', 'outcome'),
  ('figli', 'children'),
  ('grave', 'major'),
  ('paese', 'country'),
  ('stato', 'state'),
  ('unita', 'unit'),
  ('fase', 'phase'),
  ('fine', 'end'),
  ('nome', 'name'),
  ('tipo', 'type');

-- Chiave esatta (precompilazione dei questionari, suggerimenti delle scorecard, blocchi, decisioni GRC).
create function pg_temp.fk_key(k text) returns text language sql stable as $$
  select coalesce((select en from fact_key_map where it = lower(k)), k)
$$;

-- Le chiavi nelle posizioni di chiave di una condizione («chiave:», «-chiave:», «{chiave}» no) e i
-- riferimenti tra graffe («{budget_approvato}» diventa «{approved_budget}»). ex: chiavi da non toccare.
create function pg_temp.fk_cond(s text, ex text[] default '{}') returns text language plpgsql stable as $$
declare
  r record;
begin
  if s is null or s = '' then
    return s;
  end if;
  s := regexp_replace(s, '(^|[[:space:](!-])prima\.', '\1before.', 'gi');
  s := regexp_replace(s, '\{([[:space:]]*)prima\.', '{\1before.', 'gi');
  s := regexp_replace(s, '(^|[[:space:](!-])ruolo\.', '\1role.', 'gi');
  s := regexp_replace(s, '(^|[[:space:](!-])criterio\.', '\1criterion.', 'gi');
  s := regexp_replace(s, '(^|[[:space:](!-])progetto\.', '\1project.', 'gi');
  s := regexp_replace(s, '(^|[[:space:](!-])([a-z0-9_.]+)\.valuta([[:space:]]*:)', '\1\2.currency\3', 'gi');
  s := regexp_replace(s, '\{([[:space:]]*[a-z0-9_.]+)\.valuta([[:space:]]*)\}', '{\1.currency\2}', 'gi');
  for r in select it, en, replace(it, '.', '\.') as pat from fact_key_map order by length(it) desc, it loop
    continue when r.it = any(ex);
    s := regexp_replace(s, '(^|[[:space:](!-]|before\.)' || r.pat || '((\.currency)?[[:space:]]*:)', '\1' || r.en || '\2', 'gi');
    s := regexp_replace(s, '\{([[:space:]]*)(before\.)?' || r.pat || '((\.currency)?[[:space:]]*)\}', '{\1\2' || r.en || '\3}', 'gi');
  end loop;
  return s;
end
$$;

-- Segnaposto dei modelli di testo che leggono i fatti: {{chiave}}, {{prima.chiave}}, {{ruolo.x}} nelle
-- azioni delle regole; {{richiesta.chiave}} e {{progetto.chiave}} nei modelli dei documenti. I segnaposto
-- fissi (titolo, chiave, fase…) restano; il valore di prima del titolo è il fatto «before.title».
create function pg_temp.fk_tpl(s text) returns text language plpgsql stable as $$
declare
  r record;
begin
  if s is null or position('{{' in s) = 0 then
    return s;
  end if;
  s := regexp_replace(s, '\{\{([[:space:]]*)prima\.', '{{\1before.', 'gi');
  s := regexp_replace(s, '\{\{([[:space:]]*)ruolo\.', '{{\1role.', 'gi');
  s := regexp_replace(s, '\{\{([[:space:]]*[a-z0-9_.]+)\.valuta([[:space:]]*)\}\}', '{{\1.currency\2}}', 'gi');
  for r in select it, en, replace(it, '.', '\.') as pat from fact_key_map order by length(it) desc, it loop
    s := regexp_replace(s, '\{\{([[:space:]]*)before\.' || r.pat || '((\.currency)?[[:space:]]*)\}\}', '{{\1before.' || r.en || '\2}}', 'gi');
    if r.it not in ('titolo', 'chiave', 'fase', 'stato', 'tipo', 'spazio', 'data', 'oggi', 'regola', 'link') then
      s := regexp_replace(s, '\{\{([[:space:]]*)' || r.pat || '((\.currency)?[[:space:]]*)\}\}', '{{\1' || r.en || '\2}}', 'gi');
    end if;
    if r.it not in ('titolo', 'chiave', 'descrizione') then
      s := regexp_replace(s, '\{\{([[:space:]]*)(richiesta|progetto)\.' || r.pat || '([[:space:]]*)\}\}', '{{\1\2.' || r.en || '\3}}', 'gi');
    end if;
  end loop;
  return s;
end
$$;

-- Eventi delle regole: «change:<dato>» per i dati della richiesta e «at:<data>:<giorni>».
create function pg_temp.fk_event(s text) returns text language sql stable as $$
  select case
    when s ~ '^change:(stima_min|stima_max|giornate|obbligatoria|scadenza_normativa|unita|data_desiderata|valuta)$'
      then 'change:' || pg_temp.fk_key(substr(s, 8))
    when s ~ '^at:data_desiderata(:|$)' then regexp_replace(s, '^at:data_desiderata', 'at:desired_date')
    else s
  end
$$;

-- Riscrive un documento JSON: le stringhe di condizione, le chiavi di fatto, gli eventi e i modelli di testo.
-- Un oggetto con «sections» è un questionario: le chiavi delle sue domande restano.
create function pg_temp.fk_json(j jsonb, ex text[] default '{}') returns jsonb language plpgsql stable as $$
declare
  k text;
  v jsonb;
  out jsonb := '{}';
  qk text[];
begin
  if j is null then
    return j;
  end if;
  case jsonb_typeof(j)
  when 'object' then
    if jsonb_typeof(j -> 'sections') = 'array' then
      select coalesce(array_agg(distinct lower(q ->> 'key')), '{}') into qk
        from jsonb_array_elements(j -> 'sections') s,
             jsonb_array_elements(case when jsonb_typeof(s -> 'questions') = 'array' then s -> 'questions' else '[]' end) q
       where q ? 'key';
      ex := ex || qk;
    end if;
    for k, v in select * from jsonb_each(j) loop
      if jsonb_typeof(v) = 'string' then
        if k in ('condition', 'when', 'visible_when', 'applies_when', 'if', 'effective_when', 'at_risk_when') then
          v := to_jsonb(pg_temp.fk_cond(v #>> '{}', ex));
        elsif k in ('prefill', 'suggest_fact') then
          v := to_jsonb(pg_temp.fk_key(v #>> '{}'));
        elsif k = 'on' then
          v := to_jsonb(pg_temp.fk_event(v #>> '{}'));
        elsif k in ('value', 'message', 'text', 'title', 'comment', 'body') then
          v := to_jsonb(pg_temp.fk_tpl(v #>> '{}'));
        end if;
      else
        v := pg_temp.fk_json(v, ex);
      end if;
      out := out || jsonb_build_object(k, v);
    end loop;
    return out;
  when 'array' then
    return coalesce((select jsonb_agg(pg_temp.fk_json(e, ex) order by n) from jsonb_array_elements(j) with ordinality t(e, n)), '[]');
  else
    return j;
  end case;
end
$$;

-- Condizioni in colonne di testo.
update process_definitions set applies_when = pg_temp.fk_cond(applies_when) where applies_when <> pg_temp.fk_cond(applies_when);
update type_fields set visible_when = pg_temp.fk_cond(visible_when) where visible_when <> pg_temp.fk_cond(visible_when);
update org_notification_rules set when_expr = pg_temp.fk_cond(when_expr) where when_expr <> pg_temp.fk_cond(when_expr);
update webhooks set filter = pg_temp.fk_cond(filter) where filter <> pg_temp.fk_cond(filter);
update ext_change_model set condition = pg_temp.fk_cond(condition) where condition <> pg_temp.fk_cond(condition);
update waiver_classes set condition = pg_temp.fk_cond(condition) where condition <> pg_temp.fk_cond(condition);
update document_plan_rows set condition = pg_temp.fk_cond(condition) where condition <> pg_temp.fk_cond(condition);
update grc_applicability_rules set condition = pg_temp.fk_cond(condition) where condition <> pg_temp.fk_cond(condition);
update grc_effectiveness_rules set effective_when = pg_temp.fk_cond(effective_when), at_risk_when = pg_temp.fk_cond(at_risk_when)
 where effective_when <> pg_temp.fk_cond(effective_when) or at_risk_when <> pg_temp.fk_cond(at_risk_when);

-- Condizioni dentro documenti JSON. Le versioni pubblicate non si modificano: i trigger si sospendono
-- solo per questa riscrittura.
alter table process_versions disable trigger process_versions_immutable;
alter table scorecards disable trigger scorecards_immutable;
alter table requirement_catalogs disable trigger requirement_catalogs_immutable;
alter table questionnaire_templates disable trigger questionnaire_templates_immutable;

update process_versions set definition = pg_temp.fk_json(definition) where definition <> pg_temp.fk_json(definition);
update workflows set definition = pg_temp.fk_json(definition) where definition <> pg_temp.fk_json(definition);
update approval_policies set rules = pg_temp.fk_json(rules) where rules <> pg_temp.fk_json(rules);
update approval_policy_versions set rules = pg_temp.fk_json(rules) where rules <> pg_temp.fk_json(rules);
update gate_policies set rules = pg_temp.fk_json(rules) where rules <> pg_temp.fk_json(rules);
update gate_policy_versions set rules = pg_temp.fk_json(rules) where rules <> pg_temp.fk_json(rules);
update document_plan_versions set rows = pg_temp.fk_json(rows) where rows <> pg_temp.fk_json(rows);
update scorecards set criteria = pg_temp.fk_json(criteria) where criteria <> pg_temp.fk_json(criteria);
update plan_templates set phases = pg_temp.fk_json(phases) where phases <> pg_temp.fk_json(phases);
update portal_entries set form = pg_temp.fk_json(form), draft = pg_temp.fk_json(draft)
 where form <> pg_temp.fk_json(form) or draft is distinct from pg_temp.fk_json(draft);
update requirement_catalogs set definition = pg_temp.fk_json(definition) where definition <> pg_temp.fk_json(definition);
update questionnaire_templates set definition = pg_temp.fk_json(definition) where definition <> pg_temp.fk_json(definition);
update incident_schemes set definition = pg_temp.fk_json(definition) where definition <> pg_temp.fk_json(definition);
update config_proposals set payload = pg_temp.fk_json(payload), before = pg_temp.fk_json(before), changes = pg_temp.fk_json(changes)
 where payload is distinct from pg_temp.fk_json(payload) or before is distinct from pg_temp.fk_json(before)
    or changes is distinct from pg_temp.fk_json(changes);

alter table process_versions enable trigger process_versions_immutable;
alter table scorecards enable trigger scorecards_immutable;
alter table requirement_catalogs enable trigger requirement_catalogs_immutable;
alter table questionnaire_templates enable trigger questionnaire_templates_immutable;

-- Segnaposto dei modelli dei documenti.
update kb_templates set body = pg_temp.fk_tpl(body) where body <> pg_temp.fk_tpl(body);

-- Dati bloccati per fase: la chiave del dato è quella del fatto.
update type_data_locks set data_key = pg_temp.fk_key(data_key) where data_key <> pg_temp.fk_key(data_key);

-- Fatti che hanno deciso le proposte di efficacia dei controlli.
update grc_effectiveness_decisions set reason = (
    select jsonb_agg(case when jsonb_typeof(e) = 'object' and e ? 'key' then jsonb_set(e, '{key}', to_jsonb(pg_temp.fk_key(e ->> 'key'))) else e end order by n)
      from jsonb_array_elements(reason) with ordinality t(e, n))
 where jsonb_typeof(reason) = 'array' and jsonb_array_length(reason) > 0;
