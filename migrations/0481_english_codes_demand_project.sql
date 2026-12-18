-- Chiavi inglesi del modello «Dal demand al progetto»: la chiave del modello (demand_progetto diventa
-- demand_project), il ruolo «PMO di progetto» (pmo_progetto diventa project_pmo) e il modello di pagina dei
-- requisiti di business (br_requisiti_business diventa br_business_requirements). Le tre chiavi sono uniche:
-- si sostituiscono come parole intere ovunque il codice le cerca (registro dei modelli applicati, ruoli,
-- condizioni «role.<chiave>», piano documentale, approvazioni in corso, modelli di pagina).

create function pg_temp.dp_text(s text) returns text language sql immutable as $$
  select regexp_replace(regexp_replace(regexp_replace(s,
    '\mdemand_progetto\M', 'demand_project', 'g'),
    '\mpmo_progetto\M', 'project_pmo', 'g'),
    '\mbr_requisiti_business\M', 'br_business_requirements', 'g')
$$;

create function pg_temp.dp_json(j jsonb) returns jsonb language sql immutable as $$
  select case when j is null then null else pg_temp.dp_text(j::text)::jsonb end
$$;

create function pg_temp.dp_array(a text[]) returns text[] language sql immutable as $$
  select case when a is null then null else array(select pg_temp.dp_text(x) from unnest(a) with ordinality t(x, n) order by n) end
$$;

-- Registro dei modelli applicati.
update setup_applied_models set model = pg_temp.dp_text(model), key = pg_temp.dp_text(key)
 where model <> pg_temp.dp_text(model) or key <> pg_temp.dp_text(key);

-- Ruolo e chi lo usa per chiave.
update stakeholder_roles set key = 'project_pmo' where key = 'pmo_progetto';
update approval_steps set approver_role_key = pg_temp.dp_text(approver_role_key)
 where approver_role_key <> pg_temp.dp_text(approver_role_key);
update review_types set owner_roles = pg_temp.dp_array(owner_roles) where owner_roles <> pg_temp.dp_array(owner_roles);
update portfolio_settings set rank_roles = pg_temp.dp_array(rank_roles) where rank_roles <> pg_temp.dp_array(rank_roles);

-- Condizioni in colonne di testo.
update process_definitions set applies_when = pg_temp.dp_text(applies_when) where applies_when <> pg_temp.dp_text(applies_when);
update type_fields set visible_when = pg_temp.dp_text(visible_when) where visible_when <> pg_temp.dp_text(visible_when);
update org_notification_rules set when_expr = pg_temp.dp_text(when_expr) where when_expr <> pg_temp.dp_text(when_expr);
update webhooks set filter = pg_temp.dp_text(filter) where filter <> pg_temp.dp_text(filter);
update ext_change_model set condition = pg_temp.dp_text(condition) where condition <> pg_temp.dp_text(condition);
update waiver_classes set condition = pg_temp.dp_text(condition) where condition <> pg_temp.dp_text(condition);
update grc_applicability_rules set condition = pg_temp.dp_text(condition) where condition <> pg_temp.dp_text(condition);
update grc_effectiveness_rules set effective_when = pg_temp.dp_text(effective_when), at_risk_when = pg_temp.dp_text(at_risk_when)
 where effective_when <> pg_temp.dp_text(effective_when) or at_risk_when <> pg_temp.dp_text(at_risk_when);

-- Piano documentale: ruoli, condizioni e modello di pagina di ogni riga.
update document_plan_rows set
    author_role = pg_temp.dp_text(author_role), approver_role = pg_temp.dp_text(approver_role),
    reviewer_role = pg_temp.dp_text(reviewer_role), condition = pg_temp.dp_text(condition),
    template_key = pg_temp.dp_text(template_key)
 where author_role <> pg_temp.dp_text(author_role) or approver_role <> pg_temp.dp_text(approver_role)
    or reviewer_role <> pg_temp.dp_text(reviewer_role) or condition <> pg_temp.dp_text(condition)
    or template_key <> pg_temp.dp_text(template_key);
update document_plan_versions set rows = pg_temp.dp_json(rows) where rows <> pg_temp.dp_json(rows);

-- Modello di pagina e pagine nate da lui.
update kb_templates set key = pg_temp.dp_text(key) where key <> pg_temp.dp_text(key);
update kb_pages set template_key = pg_temp.dp_text(template_key) where template_key <> pg_temp.dp_text(template_key);

-- Processi, regole e politiche che nominano il ruolo. Le versioni pubblicate non si modificano: i trigger
-- si sospendono solo per questa riscrittura.
alter table scorecards disable trigger scorecards_immutable;
alter table requirement_catalogs disable trigger requirement_catalogs_immutable;
alter table questionnaire_templates disable trigger questionnaire_templates_immutable;
alter table process_versions disable trigger process_versions_immutable;
update process_versions set definition = pg_temp.dp_json(definition) where definition <> pg_temp.dp_json(definition);
alter table process_versions enable trigger process_versions_immutable;
update requirement_catalogs set definition = pg_temp.dp_json(definition) where definition <> pg_temp.dp_json(definition);
update questionnaire_templates set definition = pg_temp.dp_json(definition) where definition <> pg_temp.dp_json(definition);
alter table requirement_catalogs enable trigger requirement_catalogs_immutable;
alter table questionnaire_templates enable trigger questionnaire_templates_immutable;
update scorecards set scorer_roles = pg_temp.dp_array(scorer_roles), criteria = pg_temp.dp_json(criteria)
 where scorer_roles <> pg_temp.dp_array(scorer_roles) or criteria <> pg_temp.dp_json(criteria);
alter table scorecards enable trigger scorecards_immutable;
update workflows set definition = pg_temp.dp_json(definition) where definition <> pg_temp.dp_json(definition);
update approval_policies set rules = pg_temp.dp_json(rules) where rules <> pg_temp.dp_json(rules);
update approval_policy_versions set rules = pg_temp.dp_json(rules) where rules <> pg_temp.dp_json(rules);
update gate_policies set rules = pg_temp.dp_json(rules) where rules <> pg_temp.dp_json(rules);
update gate_policy_versions set rules = pg_temp.dp_json(rules) where rules <> pg_temp.dp_json(rules);
update plan_templates set phases = pg_temp.dp_json(phases) where phases <> pg_temp.dp_json(phases);
update incident_schemes set definition = pg_temp.dp_json(definition) where definition <> pg_temp.dp_json(definition);
update portal_entries set form = pg_temp.dp_json(form), draft = pg_temp.dp_json(draft)
 where form <> pg_temp.dp_json(form) or draft is distinct from pg_temp.dp_json(draft);
update config_proposals set payload = pg_temp.dp_json(payload), before = pg_temp.dp_json(before), changes = pg_temp.dp_json(changes)
 where payload is distinct from pg_temp.dp_json(payload) or before is distinct from pg_temp.dp_json(before)
    or changes is distinct from pg_temp.dp_json(changes);
