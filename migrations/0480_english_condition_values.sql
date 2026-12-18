-- Valori inglesi per due fatti delle condizioni salvate: lo stato del budget della richiesta
-- («budget_status: bozza» diventa «budget_status: draft») e l'esposizione dell'applicazione
-- («application.exposure: esposta» diventa «application.exposure: exposed»). Le chiavi dei fatti sono
-- già inglesi; qui cambiano solo i valori, anche dentro un elenco separato da virgole.

create temporary table condition_value_map (fact text, it text, en text, primary key (fact, it)) on commit drop;
insert into condition_value_map (fact, it, en) values
  ('budget_status', 'nessuno', 'none'),
  ('budget_status', 'bozza', 'draft'),
  ('budget_status', 'inviato', 'submitted'),
  ('budget_status', 'approvato', 'approved'),
  ('application.exposure', 'esposta', 'exposed'),
  ('application.exposure', 'interna', 'internal');

create function pg_temp.cv_cond(s text) returns text language plpgsql stable as $$
declare
  r record;
begin
  if s is null or s = '' then
    return s;
  end if;
  for r in select fact, it, en, replace(fact, '.', '\.') as pat from condition_value_map loop
    s := regexp_replace(s,
      '((^|[[:space:](!-])' || r.pat || '[[:space:]]*:[[:space:]]*([^[:space:],]+,)*)' || r.it || '(?=(,|[[:space:])]|$))',
      '\1' || r.en, 'gi');
  end loop;
  return s;
end
$$;

-- Riscrive le stringhe di condizione di un documento JSON (le stesse chiavi lette dal motore).
create function pg_temp.cv_json(j jsonb) returns jsonb language plpgsql stable as $$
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
      if jsonb_typeof(v) = 'string' then
        if k in ('condition', 'when', 'visible_when', 'applies_when', 'if', 'effective_when', 'at_risk_when') then
          v := to_jsonb(pg_temp.cv_cond(v #>> '{}'));
        end if;
      else
        v := pg_temp.cv_json(v);
      end if;
      out := out || jsonb_build_object(k, v);
    end loop;
    return out;
  when 'array' then
    return coalesce((select jsonb_agg(pg_temp.cv_json(e) order by n) from jsonb_array_elements(j) with ordinality t(e, n)), '[]');
  else
    return j;
  end case;
end
$$;

-- Condizioni in colonne di testo.
update process_definitions set applies_when = pg_temp.cv_cond(applies_when) where applies_when <> pg_temp.cv_cond(applies_when);
update type_fields set visible_when = pg_temp.cv_cond(visible_when) where visible_when <> pg_temp.cv_cond(visible_when);
update org_notification_rules set when_expr = pg_temp.cv_cond(when_expr) where when_expr <> pg_temp.cv_cond(when_expr);
update webhooks set filter = pg_temp.cv_cond(filter) where filter <> pg_temp.cv_cond(filter);
update ext_change_model set condition = pg_temp.cv_cond(condition) where condition <> pg_temp.cv_cond(condition);
update waiver_classes set condition = pg_temp.cv_cond(condition) where condition <> pg_temp.cv_cond(condition);
update document_plan_rows set condition = pg_temp.cv_cond(condition) where condition <> pg_temp.cv_cond(condition);
update grc_applicability_rules set condition = pg_temp.cv_cond(condition) where condition <> pg_temp.cv_cond(condition);
update grc_effectiveness_rules set effective_when = pg_temp.cv_cond(effective_when), at_risk_when = pg_temp.cv_cond(at_risk_when)
 where effective_when <> pg_temp.cv_cond(effective_when) or at_risk_when <> pg_temp.cv_cond(at_risk_when);

-- Condizioni dentro documenti JSON. Le versioni pubblicate non si modificano: i trigger si sospendono
-- solo per questa riscrittura.
alter table process_versions disable trigger process_versions_immutable;
alter table scorecards disable trigger scorecards_immutable;
alter table requirement_catalogs disable trigger requirement_catalogs_immutable;
alter table questionnaire_templates disable trigger questionnaire_templates_immutable;

update process_versions set definition = pg_temp.cv_json(definition) where definition <> pg_temp.cv_json(definition);
update workflows set definition = pg_temp.cv_json(definition) where definition <> pg_temp.cv_json(definition);
update approval_policies set rules = pg_temp.cv_json(rules) where rules <> pg_temp.cv_json(rules);
update approval_policy_versions set rules = pg_temp.cv_json(rules) where rules <> pg_temp.cv_json(rules);
update gate_policies set rules = pg_temp.cv_json(rules) where rules <> pg_temp.cv_json(rules);
update gate_policy_versions set rules = pg_temp.cv_json(rules) where rules <> pg_temp.cv_json(rules);
update document_plan_versions set rows = pg_temp.cv_json(rows) where rows <> pg_temp.cv_json(rows);
update scorecards set criteria = pg_temp.cv_json(criteria) where criteria <> pg_temp.cv_json(criteria);
update plan_templates set phases = pg_temp.cv_json(phases) where phases <> pg_temp.cv_json(phases);
update portal_entries set form = pg_temp.cv_json(form), draft = pg_temp.cv_json(draft)
 where form <> pg_temp.cv_json(form) or draft is distinct from pg_temp.cv_json(draft);
update requirement_catalogs set definition = pg_temp.cv_json(definition) where definition <> pg_temp.cv_json(definition);
update questionnaire_templates set definition = pg_temp.cv_json(definition) where definition <> pg_temp.cv_json(definition);
update incident_schemes set definition = pg_temp.cv_json(definition) where definition <> pg_temp.cv_json(definition);
update config_proposals set payload = pg_temp.cv_json(payload), before = pg_temp.cv_json(before), changes = pg_temp.cv_json(changes)
 where payload is distinct from pg_temp.cv_json(payload) or before is distinct from pg_temp.cv_json(before)
    or changes is distinct from pg_temp.cv_json(changes);

alter table process_versions enable trigger process_versions_immutable;
alter table scorecards enable trigger scorecards_immutable;
alter table requirement_catalogs enable trigger requirement_catalogs_immutable;
alter table questionnaire_templates enable trigger questionnaire_templates_immutable;
