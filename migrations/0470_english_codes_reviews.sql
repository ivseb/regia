-- Codici inglesi delle valutazioni di partenza: chiavi dei team, dei tipi e dei modelli di questionario,
-- chiavi delle sezioni, delle domande e delle regole dei questionari, valori delle opzioni, esiti, e il
-- catalogo dei requisiti del modello regolato. Si riscrivono le configurazioni e i dati che le usano:
-- risposte (anche la loro storia), proposte dell'AI, assegnazioni delle sezioni, prescrizioni e proposte
-- di requisiti, esiti decisi. Le stringhe dei pacchetti di partenza si traducono per corrispondenza
-- esatta; le condizioni cambiate dall'organizzazione si riscrivono solo nelle chiavi delle domande.
-- Una chiave nuova che l'organizzazione usa già per un'altra voce lascia la voce vecchia com'è.

drop table if exists pg_temp.rv_team;
create temporary table rv_team (it text primary key, en text not null) on commit drop;
insert into rv_team (it, en) values
  ('architetture', 'architecture'),
  ('infrastruttura', 'infrastructure'),
  ('sicurezza', 'security');

drop table if exists pg_temp.rv_type;
create temporary table rv_type (it text primary key, en text not null) on commit drop;
insert into rv_type (it, en) values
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

drop table if exists pg_temp.rv_tpl;
create temporary table rv_tpl (it text primary key, en text not null) on commit drop;
insert into rv_tpl (it, en) values
  ('dpia_preliminare', 'preliminary_dpia'),
  ('parere_dora', 'dora_opinion'),
  ('q_coinvolgimento_da', 'q_da_involvement'),
  ('q_dimensione', 'q_size'),
  ('q_infrastruttura', 'q_infrastructure'),
  ('q_privacy_progetto', 'q_project_privacy'),
  ('q_rischi_ai', 'q_ai_risks'),
  ('q_sicurezza_progetto', 'q_project_security'),
  ('security_applicativa', 'application_security');

-- Sezioni e domande, per modello (chiave di prima).
drop table if exists pg_temp.rv_q;
create temporary table rv_q (tpl text, it text, en text not null, primary key (tpl, it)) on commit drop;
insert into rv_q (tpl, it, en) values
  ('design_review', 'descrizione', 'description'),
  ('design_review', 'diagramma', 'diagram'),
  ('design_review', 'integrazioni', 'integrations'),
  ('design_review', 'nuove_api', 'new_apis'),
  ('design_review', 'nuove_tecnologie', 'new_technologies'),
  ('design_review', 'soluzione', 'solution'),
  ('design_review', 'tecnologie', 'technologies'),
  ('design_review', 'tipo_intervento', 'change_kind'),
  ('design_review', 'volumi', 'volumes'),
  ('dpia_preliminare', 'base_giuridica', 'legal_basis'),
  ('dpia_preliminare', 'conservazione_mesi', 'retention_months'),
  ('dpia_preliminare', 'dati_particolari', 'special_data'),
  ('dpia_preliminare', 'extra_ue', 'outside_eu'),
  ('dpia_preliminare', 'finalita', 'purpose'),
  ('dpia_preliminare', 'informativa', 'privacy_notice'),
  ('dpia_preliminare', 'interessati', 'data_subjects'),
  ('dpia_preliminare', 'larga_scala', 'large_scale'),
  ('dpia_preliminare', 'misure', 'measures'),
  ('dpia_preliminare', 'paesi', 'countries'),
  ('dpia_preliminare', 'profilazione', 'profiling'),
  ('dpia_preliminare', 'trattamento', 'processing'),
  ('parere_dora', 'continuita', 'continuity'),
  ('parere_dora', 'fornitore', 'supplier'),
  ('parere_dora', 'fornitori', 'suppliers'),
  ('parere_dora', 'funzione_critica', 'critical_function'),
  ('parere_dora', 'nuovo_fornitore', 'new_supplier'),
  ('parere_dora', 'piano_uscita', 'exit_plan'),
  ('parere_dora', 'rto_ore', 'rto_hours'),
  ('parere_dora', 'subappalto', 'subcontracting'),
  ('q_coinvolgimento_da', 'architettura', 'architecture'),
  ('q_coinvolgimento_da', 'dati_condivisi', 'shared_data'),
  ('q_coinvolgimento_da', 'integrazioni', 'integrations'),
  ('q_coinvolgimento_da', 'nuova_tecnologia', 'new_technology'),
  ('q_coinvolgimento_da', 'nuovo_componente', 'new_component'),
  ('q_coinvolgimento_da', 'scala', 'scale'),
  ('q_dimensione', 'applicazioni', 'applications'),
  ('q_dimensione', 'dipendenze', 'dependencies'),
  ('q_dimensione', 'durata', 'duration'),
  ('q_dimensione', 'misura', 'measure'),
  ('q_dimensione', 'motivo_forzatura', 'override_reason'),
  ('q_dimensione', 'persone', 'people'),
  ('q_dimensione', 'utenti', 'users'),
  ('q_infrastruttura', 'ambiente', 'environment'),
  ('q_infrastruttura', 'ambienti', 'environments'),
  ('q_infrastruttura', 'capacita', 'capacity'),
  ('q_infrastruttura', 'certificati', 'certificates'),
  ('q_infrastruttura', 'licenze', 'licenses'),
  ('q_infrastruttura', 'monitoraggio', 'monitoring'),
  ('q_infrastruttura', 'rete', 'network'),
  ('q_infrastruttura', 'ripristino', 'recovery'),
  ('q_privacy_progetto', 'base_giuridica', 'legal_basis'),
  ('q_privacy_progetto', 'categorie', 'categories'),
  ('q_privacy_progetto', 'conservazione', 'retention'),
  ('q_privacy_progetto', 'finalita', 'purpose'),
  ('q_privacy_progetto', 'fuori_ue', 'outside_eu'),
  ('q_privacy_progetto', 'minori', 'minors'),
  ('q_privacy_progetto', 'trattamento', 'processing'),
  ('q_rischi_ai', 'dati_addestramento', 'training_data'),
  ('q_rischi_ai', 'dati_inviati', 'data_sent'),
  ('q_rischi_ai', 'decisioni', 'decisions'),
  ('q_rischi_ai', 'fornitore', 'supplier'),
  ('q_rischi_ai', 'monitoraggio', 'monitoring'),
  ('q_rischi_ai', 'scopo', 'goal'),
  ('q_rischi_ai', 'uso', 'usage'),
  ('q_sicurezza_progetto', 'autenticazione', 'authentication'),
  ('q_sicurezza_progetto', 'controlli', 'controls'),
  ('q_sicurezza_progetto', 'criticita', 'criticality'),
  ('q_sicurezza_progetto', 'dati_personali', 'personal_data'),
  ('q_sicurezza_progetto', 'esposizione', 'exposure'),
  ('q_sicurezza_progetto', 'fornitori', 'suppliers'),
  ('q_sicurezza_progetto', 'note', 'notes'),
  ('q_sicurezza_progetto', 'registri', 'logging'),
  ('q_sicurezza_progetto', 'segreti', 'secrets'),
  ('q_sicurezza_progetto', 'test_precedenti', 'previous_tests'),
  ('q_sicurezza_progetto', 'usa_cloud', 'uses_cloud'),
  ('security_applicativa', 'autenticazione', 'authentication'),
  ('security_applicativa', 'cifratura_riposo', 'encryption_at_rest'),
  ('security_applicativa', 'classificazione_dati', 'data_classification'),
  ('security_applicativa', 'contesto', 'context'),
  ('security_applicativa', 'criticita', 'criticality'),
  ('security_applicativa', 'dati', 'data'),
  ('security_applicativa', 'elenco_terze_parti', 'third_party_list'),
  ('security_applicativa', 'esposizione', 'exposure'),
  ('security_applicativa', 'esposto_internet', 'internet_exposed'),
  ('security_applicativa', 'schema_architettura', 'architecture_diagram'),
  ('security_applicativa', 'segreti', 'secrets'),
  ('security_applicativa', 'terze_parti', 'third_parties'),
  ('security_applicativa', 'utenti_esterni', 'external_users');

-- Regole dei questionari (prescrizioni, requisiti, cataloghi), per modello.
drop table if exists pg_temp.rv_d;
create temporary table rv_d (tpl text, it text, en text not null, primary key (tpl, it)) on commit drop;
insert into rv_d (tpl, it, en) values
  ('design_review', 'carico', 'load_test'),
  ('design_review', 'tecnologie', 'technologies'),
  ('dpia_preliminare', 'conservazione', 'retention'),
  ('dpia_preliminare', 'dpia_completa', 'full_dpia'),
  ('dpia_preliminare', 'minori', 'minors'),
  ('dpia_preliminare', 'registro', 'register'),
  ('dpia_preliminare', 'trasferimenti', 'transfers'),
  ('parere_dora', 'clausole', 'clauses'),
  ('parere_dora', 'registro', 'register'),
  ('parere_dora', 'resilienza', 'resilience'),
  ('parere_dora', 'uscita', 'exit'),
  ('q_sicurezza_progetto', 'baseline_dati', 'baseline_data'),
  ('q_sicurezza_progetto', 'voce_cloud', 'item_cloud'),
  ('q_sicurezza_progetto', 'voce_mfa', 'item_mfa'),
  ('q_sicurezza_progetto', 'voce_segreti', 'item_secrets'),
  ('security_applicativa', 'cifratura', 'encryption'),
  ('security_applicativa', 'segreti', 'secrets');

-- Valori delle opzioni, per modello e domanda (chiavi di prima).
drop table if exists pg_temp.rv_opt;
create temporary table rv_opt (tpl text, q text, it text, en text not null, primary key (tpl, q, it)) on commit drop;
insert into rv_opt (tpl, q, it, en) values
  ('design_review', 'hosting', 'cloud_ue', 'eu_cloud'),
  ('design_review', 'tipo_intervento', 'configurazione', 'config'),
  ('design_review', 'tipo_intervento', 'dismissione', 'decommission'),
  ('design_review', 'tipo_intervento', 'modifica', 'change'),
  ('design_review', 'tipo_intervento', 'nuova', 'new'),
  ('dpia_preliminare', 'base_giuridica', 'consenso', 'consent'),
  ('dpia_preliminare', 'base_giuridica', 'contratto', 'contract'),
  ('dpia_preliminare', 'base_giuridica', 'legittimo_interesse', 'legitimate_interest'),
  ('dpia_preliminare', 'base_giuridica', 'obbligo_legale', 'legal_obligation'),
  ('dpia_preliminare', 'interessati', 'clienti', 'customers'),
  ('dpia_preliminare', 'interessati', 'dipendenti', 'employees'),
  ('dpia_preliminare', 'interessati', 'fornitori', 'suppliers'),
  ('dpia_preliminare', 'interessati', 'minori', 'minors'),
  ('q_privacy_progetto', 'categorie', 'anagrafici', 'personal_details'),
  ('q_privacy_progetto', 'categorie', 'contatto', 'contact'),
  ('q_privacy_progetto', 'categorie', 'finanziari', 'financial'),
  ('q_privacy_progetto', 'categorie', 'particolari', 'special'),
  ('q_sicurezza_progetto', 'autenticazione', 'locale', 'local'),
  ('q_sicurezza_progetto', 'autenticazione', 'nessuna', 'no_auth'),
  ('q_sicurezza_progetto', 'criticita', 'alta', 'high'),
  ('q_sicurezza_progetto', 'criticita', 'bassa', 'low'),
  ('q_sicurezza_progetto', 'criticita', 'critica', 'critical'),
  ('q_sicurezza_progetto', 'criticita', 'media', 'medium'),
  ('q_sicurezza_progetto', 'esposizione', 'Interna', 'internal'),
  ('q_sicurezza_progetto', 'esposizione', 'Internet', 'internet'),
  ('q_sicurezza_progetto', 'segreti', 'codice', 'code'),
  ('security_applicativa', 'autenticazione', 'locale', 'local'),
  ('security_applicativa', 'autenticazione', 'nessuna', 'no_auth'),
  ('security_applicativa', 'classificazione_dati', 'aggregati', 'aggregated'),
  ('security_applicativa', 'classificazione_dati', 'contrattuali', 'contractual'),
  ('security_applicativa', 'classificazione_dati', 'credenziali', 'credentials'),
  ('security_applicativa', 'classificazione_dati', 'finanziari', 'financial'),
  ('security_applicativa', 'classificazione_dati', 'particolari', 'special'),
  ('security_applicativa', 'classificazione_dati', 'personali', 'personal'),
  ('security_applicativa', 'classificazione_dati', 'pubblici', 'public'),
  ('security_applicativa', 'criticita', 'alta', 'high'),
  ('security_applicativa', 'criticita', 'bassa', 'low'),
  ('security_applicativa', 'criticita', 'critica', 'critical'),
  ('security_applicativa', 'criticita', 'media', 'medium'),
  ('security_applicativa', 'segreti', 'codice', 'code');

-- Esiti: «*» sono quelli di default, gli altri del tipo (chiave di prima).
drop table if exists pg_temp.rv_outcome;
create temporary table rv_outcome (type text, it text, en text not null, primary key (type, it)) on commit drop;
insert into rv_outcome (type, it, en) values
  ('*', 'favorevole', 'favorable'),
  ('*', 'favorevole_con_prescrizioni', 'favorable_with_directives'),
  ('*', 'non_favorevole', 'unfavorable'),
  ('coinvolgimento_da', 'coinvolta', 'involved'),
  ('coinvolgimento_da', 'non_coinvolta', 'not_involved'),
  ('dimensione_progetto', 'grande', 'large'),
  ('dimensione_progetto', 'media', 'medium'),
  ('dimensione_progetto', 'piccola', 'small');

-- Stringhe esatte dei pacchetti di partenza: ambito (modello o catalogo), proprietà JSON, prima, dopo.
drop table if exists pg_temp.rv_str;
create temporary table rv_str (scope text, prop text, it text, en text not null, primary key (scope, prop, it)) on commit drop;
insert into rv_str (scope, prop, it, en) values
  ('catalog:catalogo_regolato', 'key', 'accessi_critici', 'critical_access'),
  ('catalog:catalogo_regolato', 'key', 'dati_riservati', 'confidential_data'),
  ('catalog:catalogo_regolato', 'key', 'sempre', 'always'),
  ('catalog:catalogo_regolato', 'team', 'architetture', 'architecture'),
  ('catalog:catalogo_regolato', 'team', 'sicurezza', 'security'),
  ('catalog:catalogo_regolato', 'when', 'criticality: alta, critica', 'criticality: high, critical'),
  ('catalog:catalogo_regolato', 'when', 'data_classification: personali, particolari, finanziari, credenziali', 'data_classification: personal, special, financial, credentials'),
  ('tpl:design_review', 'key', 'carico', 'load_test'),
  ('tpl:design_review', 'key', 'descrizione', 'description'),
  ('tpl:design_review', 'key', 'diagramma', 'diagram'),
  ('tpl:design_review', 'key', 'integrazioni', 'integrations'),
  ('tpl:design_review', 'key', 'nuove_api', 'new_apis'),
  ('tpl:design_review', 'key', 'nuove_tecnologie', 'new_technologies'),
  ('tpl:design_review', 'key', 'soluzione', 'solution'),
  ('tpl:design_review', 'key', 'tecnologie', 'technologies'),
  ('tpl:design_review', 'key', 'tipo_intervento', 'change_kind'),
  ('tpl:design_review', 'key', 'volumi', 'volumes'),
  ('tpl:design_review', 'value', 'cloud_ue', 'eu_cloud'),
  ('tpl:design_review', 'value', 'configurazione', 'config'),
  ('tpl:design_review', 'value', 'dismissione', 'decommission'),
  ('tpl:design_review', 'value', 'modifica', 'change'),
  ('tpl:design_review', 'value', 'nuova', 'new'),
  ('tpl:design_review', 'visible_when', 'nuove_api: sì', 'new_apis: sì'),
  ('tpl:design_review', 'visible_when', 'nuove_tecnologie: sì', 'new_technologies: sì'),
  ('tpl:design_review', 'when', 'nuove_api: sì standard_api: no', 'new_apis: sì standard_api: no'),
  ('tpl:design_review', 'when', 'nuove_tecnologie: sì', 'new_technologies: sì'),
  ('tpl:design_review', 'when', 'volumi: >1000000', 'volumes: >1000000'),
  ('tpl:dpia_preliminare', 'key', 'base_giuridica', 'legal_basis'),
  ('tpl:dpia_preliminare', 'key', 'conservazione', 'retention'),
  ('tpl:dpia_preliminare', 'key', 'conservazione_mesi', 'retention_months'),
  ('tpl:dpia_preliminare', 'key', 'dati_particolari', 'special_data'),
  ('tpl:dpia_preliminare', 'key', 'dpia_completa', 'full_dpia'),
  ('tpl:dpia_preliminare', 'key', 'extra_ue', 'outside_eu'),
  ('tpl:dpia_preliminare', 'key', 'finalita', 'purpose'),
  ('tpl:dpia_preliminare', 'key', 'informativa', 'privacy_notice'),
  ('tpl:dpia_preliminare', 'key', 'interessati', 'data_subjects'),
  ('tpl:dpia_preliminare', 'key', 'larga_scala', 'large_scale'),
  ('tpl:dpia_preliminare', 'key', 'minori', 'minors'),
  ('tpl:dpia_preliminare', 'key', 'misure', 'measures'),
  ('tpl:dpia_preliminare', 'key', 'paesi', 'countries'),
  ('tpl:dpia_preliminare', 'key', 'profilazione', 'profiling'),
  ('tpl:dpia_preliminare', 'key', 'registro', 'register'),
  ('tpl:dpia_preliminare', 'key', 'trasferimenti', 'transfers'),
  ('tpl:dpia_preliminare', 'key', 'trattamento', 'processing'),
  ('tpl:dpia_preliminare', 'value', 'clienti', 'customers'),
  ('tpl:dpia_preliminare', 'value', 'consenso', 'consent'),
  ('tpl:dpia_preliminare', 'value', 'contratto', 'contract'),
  ('tpl:dpia_preliminare', 'value', 'dipendenti', 'employees'),
  ('tpl:dpia_preliminare', 'value', 'fornitori', 'suppliers'),
  ('tpl:dpia_preliminare', 'value', 'legittimo_interesse', 'legitimate_interest'),
  ('tpl:dpia_preliminare', 'value', 'minori', 'minors'),
  ('tpl:dpia_preliminare', 'value', 'obbligo_legale', 'legal_obligation'),
  ('tpl:dpia_preliminare', 'visible_when', 'extra_ue: sì', 'outside_eu: sì'),
  ('tpl:dpia_preliminare', 'when', 'conservazione_mesi: >120', 'retention_months: >120'),
  ('tpl:dpia_preliminare', 'when', 'dati_particolari: sì oppure profilazione: sì oppure larga_scala: sì', 'special_data: sì oppure profiling: sì oppure large_scale: sì'),
  ('tpl:dpia_preliminare', 'when', 'extra_ue: sì', 'outside_eu: sì'),
  ('tpl:dpia_preliminare', 'when', 'finalita: presente', 'purpose: presente'),
  ('tpl:dpia_preliminare', 'when', 'interessati: minori', 'data_subjects: minors'),
  ('tpl:parere_dora', 'key', 'clausole', 'clauses'),
  ('tpl:parere_dora', 'key', 'continuita', 'continuity'),
  ('tpl:parere_dora', 'key', 'fornitore', 'supplier'),
  ('tpl:parere_dora', 'key', 'fornitori', 'suppliers'),
  ('tpl:parere_dora', 'key', 'funzione_critica', 'critical_function'),
  ('tpl:parere_dora', 'key', 'nuovo_fornitore', 'new_supplier'),
  ('tpl:parere_dora', 'key', 'piano_uscita', 'exit_plan'),
  ('tpl:parere_dora', 'key', 'registro', 'register'),
  ('tpl:parere_dora', 'key', 'resilienza', 'resilience'),
  ('tpl:parere_dora', 'key', 'rto_ore', 'rto_hours'),
  ('tpl:parere_dora', 'key', 'subappalto', 'subcontracting'),
  ('tpl:parere_dora', 'key', 'uscita', 'exit'),
  ('tpl:parere_dora', 'visible_when', 'funzione_critica: sì', 'critical_function: sì'),
  ('tpl:parere_dora', 'visible_when', 'nuovo_fornitore: sì', 'new_supplier: sì'),
  ('tpl:parere_dora', 'when', 'funzione_critica: sì', 'critical_function: sì'),
  ('tpl:parere_dora', 'when', 'nuovo_fornitore: sì', 'new_supplier: sì'),
  ('tpl:parere_dora', 'when', 'nuovo_fornitore: sì funzione_critica: sì', 'new_supplier: sì critical_function: sì'),
  ('tpl:parere_dora', 'when', 'piano_uscita: no', 'exit_plan: no'),
  ('tpl:q_coinvolgimento_da', 'key', 'architettura', 'architecture'),
  ('tpl:q_coinvolgimento_da', 'key', 'dati_condivisi', 'shared_data'),
  ('tpl:q_coinvolgimento_da', 'key', 'integrazioni', 'integrations'),
  ('tpl:q_coinvolgimento_da', 'key', 'nuova_tecnologia', 'new_technology'),
  ('tpl:q_coinvolgimento_da', 'key', 'nuovo_componente', 'new_component'),
  ('tpl:q_coinvolgimento_da', 'key', 'scala', 'scale'),
  ('tpl:q_coinvolgimento_da', 'outcome', 'coinvolta', 'involved'),
  ('tpl:q_coinvolgimento_da', 'outcome', 'non_coinvolta', 'not_involved'),
  ('tpl:q_dimensione', 'key', 'applicazioni', 'applications'),
  ('tpl:q_dimensione', 'key', 'dipendenze', 'dependencies'),
  ('tpl:q_dimensione', 'key', 'durata', 'duration'),
  ('tpl:q_dimensione', 'key', 'misura', 'measure'),
  ('tpl:q_dimensione', 'key', 'motivo_forzatura', 'override_reason'),
  ('tpl:q_dimensione', 'key', 'persone', 'people'),
  ('tpl:q_dimensione', 'key', 'utenti', 'users'),
  ('tpl:q_dimensione', 'outcome', 'grande', 'large'),
  ('tpl:q_dimensione', 'outcome', 'media', 'medium'),
  ('tpl:q_dimensione', 'outcome', 'piccola', 'small'),
  ('tpl:q_infrastruttura', 'key', 'ambiente', 'environment'),
  ('tpl:q_infrastruttura', 'key', 'ambienti', 'environments'),
  ('tpl:q_infrastruttura', 'key', 'capacita', 'capacity'),
  ('tpl:q_infrastruttura', 'key', 'certificati', 'certificates'),
  ('tpl:q_infrastruttura', 'key', 'licenze', 'licenses'),
  ('tpl:q_infrastruttura', 'key', 'monitoraggio', 'monitoring'),
  ('tpl:q_infrastruttura', 'key', 'rete', 'network'),
  ('tpl:q_infrastruttura', 'key', 'ripristino', 'recovery'),
  ('tpl:q_privacy_progetto', 'key', 'base_giuridica', 'legal_basis'),
  ('tpl:q_privacy_progetto', 'key', 'categorie', 'categories'),
  ('tpl:q_privacy_progetto', 'key', 'conservazione', 'retention'),
  ('tpl:q_privacy_progetto', 'key', 'finalita', 'purpose'),
  ('tpl:q_privacy_progetto', 'key', 'fuori_ue', 'outside_eu'),
  ('tpl:q_privacy_progetto', 'key', 'minori', 'minors'),
  ('tpl:q_privacy_progetto', 'key', 'trattamento', 'processing'),
  ('tpl:q_privacy_progetto', 'value', 'anagrafici', 'personal_details'),
  ('tpl:q_privacy_progetto', 'value', 'contatto', 'contact'),
  ('tpl:q_privacy_progetto', 'value', 'finanziari', 'financial'),
  ('tpl:q_privacy_progetto', 'value', 'particolari', 'special'),
  ('tpl:q_rischi_ai', 'key', 'dati_addestramento', 'training_data'),
  ('tpl:q_rischi_ai', 'key', 'dati_inviati', 'data_sent'),
  ('tpl:q_rischi_ai', 'key', 'decisioni', 'decisions'),
  ('tpl:q_rischi_ai', 'key', 'fornitore', 'supplier'),
  ('tpl:q_rischi_ai', 'key', 'monitoraggio', 'monitoring'),
  ('tpl:q_rischi_ai', 'key', 'scopo', 'goal'),
  ('tpl:q_rischi_ai', 'key', 'uso', 'usage'),
  ('tpl:q_rischi_ai', 'visible_when', 'fornitore: sì', 'supplier: sì'),
  ('tpl:q_sicurezza_progetto', 'baselines', 'accessi_critici', 'critical_access'),
  ('tpl:q_sicurezza_progetto', 'baselines', 'dati_riservati', 'confidential_data'),
  ('tpl:q_sicurezza_progetto', 'catalog', 'catalogo_regolato', 'regulated_catalog'),
  ('tpl:q_sicurezza_progetto', 'dossier', 'applicazione.criticita', 'application.criticality'),
  ('tpl:q_sicurezza_progetto', 'dossier', 'dati_personali', 'personal_data'),
  ('tpl:q_sicurezza_progetto', 'dossier', 'esposizione_progetto', 'project_exposure'),
  ('tpl:q_sicurezza_progetto', 'dossier', 'fornitori_esterni', 'external_suppliers'),
  ('tpl:q_sicurezza_progetto', 'dossier', 'usa_cloud', 'uses_cloud'),
  ('tpl:q_sicurezza_progetto', 'key', 'autenticazione', 'authentication'),
  ('tpl:q_sicurezza_progetto', 'key', 'baseline_dati', 'baseline_data'),
  ('tpl:q_sicurezza_progetto', 'key', 'controlli', 'controls'),
  ('tpl:q_sicurezza_progetto', 'key', 'criticita', 'criticality'),
  ('tpl:q_sicurezza_progetto', 'key', 'dati_personali', 'personal_data'),
  ('tpl:q_sicurezza_progetto', 'key', 'esposizione', 'exposure'),
  ('tpl:q_sicurezza_progetto', 'key', 'fornitori', 'suppliers'),
  ('tpl:q_sicurezza_progetto', 'key', 'note', 'notes'),
  ('tpl:q_sicurezza_progetto', 'key', 'registri', 'logging'),
  ('tpl:q_sicurezza_progetto', 'key', 'segreti', 'secrets'),
  ('tpl:q_sicurezza_progetto', 'key', 'test_precedenti', 'previous_tests'),
  ('tpl:q_sicurezza_progetto', 'key', 'usa_cloud', 'uses_cloud'),
  ('tpl:q_sicurezza_progetto', 'key', 'voce_cloud', 'item_cloud'),
  ('tpl:q_sicurezza_progetto', 'key', 'voce_mfa', 'item_mfa'),
  ('tpl:q_sicurezza_progetto', 'key', 'voce_segreti', 'item_secrets'),
  ('tpl:q_sicurezza_progetto', 'value', 'Interna', 'internal'),
  ('tpl:q_sicurezza_progetto', 'value', 'Internet', 'internet'),
  ('tpl:q_sicurezza_progetto', 'value', 'alta', 'high'),
  ('tpl:q_sicurezza_progetto', 'value', 'bassa', 'low'),
  ('tpl:q_sicurezza_progetto', 'value', 'codice', 'code'),
  ('tpl:q_sicurezza_progetto', 'value', 'critica', 'critical'),
  ('tpl:q_sicurezza_progetto', 'value', 'locale', 'local'),
  ('tpl:q_sicurezza_progetto', 'value', 'media', 'medium'),
  ('tpl:q_sicurezza_progetto', 'value', 'nessuna', 'no_auth'),
  ('tpl:q_sicurezza_progetto', 'visible_when', 'esposizione: Internet', 'exposure: internet'),
  ('tpl:q_sicurezza_progetto', 'when', 'dati_personali: sì', 'personal_data: sì'),
  ('tpl:q_sicurezza_progetto', 'when', 'esposizione: Internet', 'exposure: internet'),
  ('tpl:q_sicurezza_progetto', 'when', 'segreti: codice', 'secrets: code'),
  ('tpl:q_sicurezza_progetto', 'when', 'usa_cloud: sì', 'uses_cloud: sì'),
  ('tpl:security_applicativa', 'key', 'autenticazione', 'authentication'),
  ('tpl:security_applicativa', 'key', 'cifratura', 'encryption'),
  ('tpl:security_applicativa', 'key', 'cifratura_riposo', 'encryption_at_rest'),
  ('tpl:security_applicativa', 'key', 'classificazione_dati', 'data_classification'),
  ('tpl:security_applicativa', 'key', 'contesto', 'context'),
  ('tpl:security_applicativa', 'key', 'criticita', 'criticality'),
  ('tpl:security_applicativa', 'key', 'dati', 'data'),
  ('tpl:security_applicativa', 'key', 'elenco_terze_parti', 'third_party_list'),
  ('tpl:security_applicativa', 'key', 'esposizione', 'exposure'),
  ('tpl:security_applicativa', 'key', 'esposto_internet', 'internet_exposed'),
  ('tpl:security_applicativa', 'key', 'schema_architettura', 'architecture_diagram'),
  ('tpl:security_applicativa', 'key', 'segreti', 'secrets'),
  ('tpl:security_applicativa', 'key', 'terze_parti', 'third_parties'),
  ('tpl:security_applicativa', 'key', 'utenti_esterni', 'external_users'),
  ('tpl:security_applicativa', 'value', 'aggregati', 'aggregated'),
  ('tpl:security_applicativa', 'value', 'alta', 'high'),
  ('tpl:security_applicativa', 'value', 'bassa', 'low'),
  ('tpl:security_applicativa', 'value', 'codice', 'code'),
  ('tpl:security_applicativa', 'value', 'contrattuali', 'contractual'),
  ('tpl:security_applicativa', 'value', 'credenziali', 'credentials'),
  ('tpl:security_applicativa', 'value', 'critica', 'critical'),
  ('tpl:security_applicativa', 'value', 'finanziari', 'financial'),
  ('tpl:security_applicativa', 'value', 'locale', 'local'),
  ('tpl:security_applicativa', 'value', 'media', 'medium'),
  ('tpl:security_applicativa', 'value', 'nessuna', 'no_auth'),
  ('tpl:security_applicativa', 'value', 'particolari', 'special'),
  ('tpl:security_applicativa', 'value', 'personali', 'personal'),
  ('tpl:security_applicativa', 'value', 'pubblici', 'public'),
  ('tpl:security_applicativa', 'visible_when', 'esposto_internet: sì', 'internet_exposed: sì'),
  ('tpl:security_applicativa', 'visible_when', 'esposto_internet: sì -autenticazione: nessuna', 'internet_exposed: sì -authentication: no_auth'),
  ('tpl:security_applicativa', 'visible_when', 'terze_parti: sì', 'third_parties: sì'),
  ('tpl:security_applicativa', 'when', 'autenticazione: locale', 'authentication: local'),
  ('tpl:security_applicativa', 'when', 'cifratura_riposo: no classificazione_dati: personali, particolari, finanziari, credenziali', 'encryption_at_rest: no data_classification: personal, special, financial, credentials'),
  ('tpl:security_applicativa', 'when', 'criticita: alta, critica esposto_internet: sì', 'criticality: high, critical internet_exposed: sì'),
  ('tpl:security_applicativa', 'when', 'esposto_internet: sì', 'internet_exposed: sì'),
  ('tpl:security_applicativa', 'when', 'esposto_internet: sì mfa: no', 'internet_exposed: sì mfa: no'),
  ('tpl:security_applicativa', 'when', 'segreti: config, codice', 'secrets: config, code');

-- Campi del progetto del modello regolato, per i legami del dossier e i campi scritti dagli esiti.
drop table if exists pg_temp.rv_field;
create temporary table rv_field (it text primary key, en text not null) on commit drop;
insert into rv_field (it, en) values
  ('budget_automazione', 'automation_budget'),
  ('budget_sviluppo', 'development_budget'),
  ('classe_sicurezza', 'security_class'),
  ('coinvolgimento_da', 'da_involvement'),
  ('dati_personali', 'personal_data'),
  ('dimensione_progetto', 'project_size'),
  ('esposizione_progetto', 'project_exposure'),
  ('fornitori_esterni', 'external_suppliers'),
  ('funzione_critica_progetto', 'project_critical_function'),
  ('giorni_sviluppo', 'development_days'),
  ('giorni_test', 'test_days'),
  ('metodologia', 'methodology'),
  ('motivo_dimensione', 'size_reason'),
  ('usa_ai', 'uses_ai'),
  ('usa_cloud', 'uses_cloud');

-- Dati dell'applicazione letti dal dossier («applicazione.criticita» diventa «application.criticality»).
drop table if exists pg_temp.rv_app;
create temporary table rv_app (it text primary key, en text not null) on commit drop;
insert into rv_app (it, en) values
  ('criticita', 'criticality'),
  ('classificazione_dati', 'data_classification'),
  ('funzione_critica', 'critical_function'),
  ('hosting', 'hosting');

-- Le chiavi delle domande nelle condizioni di un modello («dati_personali: sì»).
create or replace function pg_temp.rv_qcond(s text, tpl text) returns text language plpgsql stable as $$
declare
  r record;
begin
  if s is null or s = '' then
    return s;
  end if;
  for r in select it, en from rv_q where rv_q.tpl = rv_qcond.tpl order by length(it) desc, it loop
    s := regexp_replace(s, '(^|[[:space:](!-])' || r.it || '([[:space:]]*:)', '\1' || r.en || '\2', 'g');
  end loop;
  return s;
end
$$;

create or replace function pg_temp.rv_dossier(s text) returns text language sql stable as $$
  select case
    when s like 'applicazione.%' then 'application.' || coalesce((select en from rv_app where it = substr(s, 14)), substr(s, 14))
    else coalesce((select en from rv_field where it = s), s)
  end
$$;

-- Una stringa: corrispondenza esatta nell'ambito, poi le regole generali per proprietà.
create or replace function pg_temp.rv_one(v text, prop text, scope text, tpl text) returns text language plpgsql stable as $$
declare
  e text;
begin
  select en into e from rv_str where rv_str.scope = rv_one.scope and rv_str.prop = rv_one.prop and it = v;
  if e is not null then
    return e;
  end if;
  if prop = 'team' then
    return coalesce((select en from rv_team where it = v), v);
  elsif prop = 'dossier' then
    return pg_temp.rv_dossier(v);
  elsif prop = 'outcome' then
    return coalesce((select en from rv_outcome where type = '*' and it = v), v);
  elsif prop = 'catalog' then
    return case when v = 'catalogo_regolato' then 'regulated_catalog' else v end;
  elsif tpl is not null and prop in ('visible_when', 'when') then
    return pg_temp.rv_qcond(v, tpl);
  end if;
  return v;
end
$$;

-- Riscrive un documento JSON (definizione di un questionario o di un catalogo).
create or replace function pg_temp.rv_walk(j jsonb, scope text, tpl text, prop text default null) returns jsonb language plpgsql stable as $$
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
      out := out || jsonb_build_object(k, pg_temp.rv_walk(v, scope, tpl, k));
    end loop;
    return out;
  when 'array' then
    return coalesce((select jsonb_agg(pg_temp.rv_walk(e, scope, tpl, prop) order by n) from jsonb_array_elements(j) with ordinality t(e, n)), '[]');
  when 'string' then
    if prop is null then
      return j;
    end if;
    return to_jsonb(pg_temp.rv_one(j #>> '{}', prop, scope, tpl));
  else
    return j;
  end case;
end
$$;

-- Valore di una risposta: un'opzione o un elenco di opzioni della domanda.
create or replace function pg_temp.rv_val(v jsonb, tpl text, q text) returns jsonb language plpgsql stable as $$
begin
  if v is null then
    return v;
  elsif jsonb_typeof(v) = 'string' then
    return coalesce((select to_jsonb(en) from rv_opt where rv_opt.tpl = rv_val.tpl and rv_opt.q = rv_val.q and it = v #>> '{}'), v);
  elsif jsonb_typeof(v) = 'array' then
    return coalesce((select jsonb_agg(pg_temp.rv_val(e, tpl, q) order by n) from jsonb_array_elements(v) with ordinality t(e, n)), '[]');
  end if;
  return v;
end
$$;

create or replace function pg_temp.rv_qkey(tpl text, k text) returns text language sql stable as $$
  select coalesce((select en from rv_q where rv_q.tpl = rv_qkey.tpl and it = k), k)
$$;

create or replace function pg_temp.rv_dkey(tpl text, k text) returns text language sql stable as $$
  select coalesce((select en from rv_d where rv_d.tpl = rv_dkey.tpl and it = k), k)
$$;

-- Risposte riassunte della valutazione: {domanda: {v, by, at, src, ai}}.
create or replace function pg_temp.rv_answers(a jsonb, tpl text) returns jsonb language sql stable as $$
  select coalesce(jsonb_object_agg(pg_temp.rv_qkey(tpl, k),
           case when jsonb_typeof(v) = 'object' and v ? 'v' then jsonb_set(v, '{v}', pg_temp.rv_val(v -> 'v', tpl, k)) else v end), '{}')
    from jsonb_each(a) t(k, v)
$$;

-- Il modello di ogni valutazione, con la chiave di prima.
drop table if exists pg_temp.rv_review;
create temporary table rv_review on commit drop as
  select x.element_id as review_id, t.key as tpl, rt.key as type
    from ext_review x
    left join questionnaire_templates t on t.id = x.template_id
    left join review_types rt on rt.id = x.review_type_id;
create index on rv_review (review_id);

-- Definizioni dei modelli e dei cataloghi. Le versioni pubblicate non si modificano: i trigger si
-- sospendono solo per questa riscrittura.
alter table questionnaire_templates disable trigger questionnaire_templates_immutable;
update questionnaire_templates set definition = pg_temp.rv_walk(definition, 'tpl:' || key, key)
 where definition <> pg_temp.rv_walk(definition, 'tpl:' || key, key);
alter table questionnaire_templates enable trigger questionnaire_templates_immutable;

alter table requirement_catalogs disable trigger requirement_catalogs_immutable;
update requirement_catalogs set definition = pg_temp.rv_walk(definition, 'catalog:' || key, null)
 where definition <> pg_temp.rv_walk(definition, 'catalog:' || key, null);
alter table requirement_catalogs enable trigger requirement_catalogs_immutable;

-- Risposte e loro storia (la storia non si modifica: il trigger si sospende solo qui).
alter table questionnaire_answers disable trigger questionnaire_answers_no_update;
update questionnaire_answers a set question_key = pg_temp.rv_qkey(r.tpl, a.question_key), value = pg_temp.rv_val(a.value, r.tpl, a.question_key)
  from rv_review r
 where r.review_id = a.review_id and r.tpl is not null
   and (a.question_key <> pg_temp.rv_qkey(r.tpl, a.question_key) or a.value is distinct from pg_temp.rv_val(a.value, r.tpl, a.question_key));
alter table questionnaire_answers enable trigger questionnaire_answers_no_update;

update questionnaire_ai_proposals a set question_key = pg_temp.rv_qkey(r.tpl, a.question_key), value = pg_temp.rv_val(a.value, r.tpl, a.question_key)
  from rv_review r
 where r.review_id = a.review_id and r.tpl is not null
   and (a.question_key <> pg_temp.rv_qkey(r.tpl, a.question_key) or a.value is distinct from pg_temp.rv_val(a.value, r.tpl, a.question_key));

update questionnaire_assignments a set section_key = pg_temp.rv_qkey(r.tpl, a.section_key)
  from rv_review r
 where r.review_id = a.review_id and r.tpl is not null and a.section_key <> pg_temp.rv_qkey(r.tpl, a.section_key)
   and not exists (select 1 from questionnaire_assignments b
                    where b.tenant_id = a.tenant_id and b.review_id = a.review_id and b.section_key = pg_temp.rv_qkey(r.tpl, a.section_key));

update ext_review x set answers = pg_temp.rv_answers(x.answers, r.tpl)
  from rv_review r
 where r.review_id = x.element_id and r.tpl is not null and jsonb_typeof(x.answers) = 'object'
   and x.answers <> pg_temp.rv_answers(x.answers, r.tpl);

-- Regole dei questionari nelle prescrizioni e nelle proposte che hanno generato.
update review_prescriptions p set rule_key = pg_temp.rv_dkey(r.tpl, p.rule_key)
  from rv_review r
 where r.review_id = p.review_id and p.rule_key <> pg_temp.rv_dkey(r.tpl, p.rule_key);
update review_requirement_proposals p set rule_key = pg_temp.rv_dkey(r.tpl, p.rule_key)
  from rv_review r
 where r.review_id = p.review_id and p.rule_key <> pg_temp.rv_dkey(r.tpl, p.rule_key);
update review_catalog_proposals p
   set rule_key = pg_temp.rv_dkey(r.tpl, p.rule_key),
       catalog_key = case when p.catalog_key = 'catalogo_regolato' then 'regulated_catalog' else p.catalog_key end,
       baselines = coalesce((select array_agg(coalesce(s.en, b) order by n)
                               from unnest(p.baselines) with ordinality u(b, n)
                               left join rv_str s on s.scope = 'catalog:catalogo_regolato' and s.prop = 'key' and s.it = b), p.baselines)
  from rv_review r
 where r.review_id = p.review_id;
update ext_requirement q set rule_key = pg_temp.rv_dkey(r.tpl, q.rule_key)
  from rv_review r
 where r.review_id = q.review_id and q.rule_key is not null and q.rule_key <> pg_temp.rv_dkey(r.tpl, q.rule_key);
update ext_requirement set
       baseline_key = coalesce((select en from rv_str where scope = 'catalog:catalogo_regolato' and prop = 'key' and it = baseline_key), baseline_key),
       catalog_key = 'regulated_catalog'
 where catalog_key = 'catalogo_regolato';

-- Esiti: tipi, valutazioni decise, campi scritti dall'esito.
update ext_review x set outcome = coalesce(
         (select en from rv_outcome o where o.type = r.type and o.it = x.outcome),
         (select en from rv_outcome o where o.type = '*' and o.it = x.outcome), x.outcome)
  from rv_review r
 where r.review_id = x.element_id and x.outcome is not null;

create or replace function pg_temp.rv_outcomes(o jsonb, type text) returns jsonb language sql stable as $$
  select coalesce(jsonb_agg(case when jsonb_typeof(e) = 'object' and e ? 'key' then
           jsonb_set(e, '{key}', to_jsonb(coalesce((select en from rv_outcome where rv_outcome.type = rv_outcomes.type and it = e ->> 'key'),
                                                   (select en from rv_outcome where rv_outcome.type = '*' and it = e ->> 'key'), e ->> 'key')))
           else e end order by n), '[]')
    from jsonb_array_elements(o) with ordinality t(e, n)
$$;

-- Un campo scritto dall'esito: {source: "outcome" | "answer:<domanda>", field, map: {esito: valore}}.
create or replace function pg_temp.rv_output_one(e jsonb, type text, tpl text) returns jsonb language plpgsql stable as $$
begin
  if jsonb_typeof(e) <> 'object' then
    return e;
  end if;
  if e ? 'field' then
    e := jsonb_set(e, '{field}', to_jsonb(coalesce((select en from rv_field where it = e ->> 'field'), e ->> 'field')));
  end if;
  if e ->> 'source' like 'answer:%' then
    e := jsonb_set(e, '{source}', to_jsonb('answer:' || pg_temp.rv_qkey(tpl, substr(e ->> 'source', 8))));
  end if;
  if jsonb_typeof(e -> 'map') = 'object' then
    e := jsonb_set(e, '{map}', (
      select coalesce(jsonb_object_agg(coalesce((select en from rv_outcome o where o.type = rv_output_one.type and o.it = mk),
                                                (select en from rv_outcome o where o.type = '*' and o.it = mk), mk), mv), '{}')
        from jsonb_each(e -> 'map') m(mk, mv)));
  end if;
  return e;
end
$$;

create or replace function pg_temp.rv_output(o jsonb, type text, tpl text) returns jsonb language sql stable as $$
  select coalesce(jsonb_agg(pg_temp.rv_output_one(e, type, tpl) order by n), '[]')
    from jsonb_array_elements(o) with ordinality t(e, n)
$$;

update review_types set outcomes = pg_temp.rv_outcomes(outcomes, key)
 where jsonb_typeof(outcomes) = 'array' and outcomes <> pg_temp.rv_outcomes(outcomes, key);
update review_types set output_fields = pg_temp.rv_output(output_fields, key, template_key)
 where jsonb_typeof(output_fields) = 'array' and jsonb_array_length(output_fields) > 0
   and output_fields <> pg_temp.rv_output(output_fields, key, template_key);

-- Chiavi. Prima i riferimenti tra voci, poi le voci; anche le versioni pubblicate cambiano chiave.
alter table questionnaire_templates disable trigger questionnaire_templates_immutable;
alter table requirement_catalogs disable trigger requirement_catalogs_immutable;
update review_types t set template_key = m.en
  from rv_tpl m
 where t.template_key = m.it
   and not exists (select 1 from questionnaire_templates q where q.tenant_id = t.tenant_id and q.key = m.en);
update questionnaire_templates t set key = m.en
  from rv_tpl m
 where t.key = m.it
   and not exists (select 1 from questionnaire_templates q where q.tenant_id = t.tenant_id and q.key = m.en);
update review_types t set key = m.en
  from rv_type m
 where t.key = m.it
   and not exists (select 1 from review_types q where q.tenant_id = t.tenant_id and q.key = m.en);
update review_teams t set key = m.en
  from rv_team m
 where t.key = m.it
   and not exists (select 1 from review_teams q where q.tenant_id = t.tenant_id and q.key = m.en);
update requirement_catalogs c set key = 'regulated_catalog'
 where c.key = 'catalogo_regolato'
   and not exists (select 1 from requirement_catalogs q where q.tenant_id = c.tenant_id and q.key = 'regulated_catalog');
update setup_applied_models a set key = 'regulated_catalog'
 where a.kind = 'catalog' and a.key = 'catalogo_regolato'
   and not exists (select 1 from setup_applied_models q where q.tenant_id = a.tenant_id and q.kind = 'catalog' and q.key = 'regulated_catalog');
alter table questionnaire_templates enable trigger questionnaire_templates_immutable;
alter table requirement_catalogs enable trigger requirement_catalogs_immutable;
