-- Codici inglesi della politica della pipeline e dell'aderenza.
-- Le chiavi delle classi proposte nella politica di partenza («funzione_critica», «criticita_alta» e la
-- classe di riserva «altre») diventano «critical_function», «high_criticality» e «others»: nelle versioni
-- salvate della politica e nelle pull request di adozione che ricordano la classe. Una politica che usa
-- già una delle chiavi nuove per un'altra classe resta com'è.
-- Il fatto «pipeline_adherence» vale ora adherent, partial, out_of_policy o not_on_pipeline (prima
-- aderente, parziale, fuori_politica, non_in_pipeline): le condizioni salvate che confrontano quel fatto
-- con i valori di prima si riscrivono, solo nella clausola del fatto.

drop table if exists pg_temp.dso_class_map;
create temporary table dso_class_map (it text primary key, en text not null) on commit drop;
insert into dso_class_map (it, en) values
  ('funzione_critica', 'critical_function'),
  ('criticita_alta', 'high_criticality'),
  ('altre', 'others');

create or replace function pg_temp.dso_class(k text) returns text language sql stable as $$
  select coalesce((select en from dso_class_map where it = k), k)
$$;

-- Le chiavi di una definizione della politica: quelle delle classi e quella di riserva.
create or replace function pg_temp.dso_policy_keys(d jsonb) returns text[] language sql immutable as $$
  select coalesce(array_agg(k), '{}') from (
    select c ->> 'key' as k
      from jsonb_array_elements(case when jsonb_typeof(d -> 'classes') = 'array' then d -> 'classes' else '[]' end) c
    union all
    select d #>> '{fallback,key}'
  ) x where k is not null
$$;

create or replace function pg_temp.dso_policy(d jsonb) returns jsonb language plpgsql stable as $$
begin
  if jsonb_typeof(d -> 'classes') = 'array' then
    d := jsonb_set(d, '{classes}', (
      select coalesce(jsonb_agg(case when jsonb_typeof(c) = 'object' and c ? 'key'
                                     then jsonb_set(c, '{key}', to_jsonb(pg_temp.dso_class(c ->> 'key'))) else c end order by n), '[]')
        from jsonb_array_elements(d -> 'classes') with ordinality t(c, n)));
  end if;
  if d #>> '{fallback,key}' is not null then
    d := jsonb_set(d, '{fallback,key}', to_jsonb(pg_temp.dso_class(d #>> '{fallback,key}')));
  end if;
  return d;
end
$$;

update pipeline_policy_versions set definition = pg_temp.dso_policy(definition)
 where pg_temp.dso_policy_keys(definition) && array['funzione_critica', 'criticita_alta', 'altre']
   and not pg_temp.dso_policy_keys(definition) && array['critical_function', 'high_criticality', 'others'];

update pipeline_adoptions a set class_key = pg_temp.dso_class(a.class_key)
 where a.class_key in ('funzione_critica', 'criticita_alta', 'altre')
   and not exists (select 1 from pipeline_policy_versions v
                    where v.tenant_id = a.tenant_id and v.version = a.policy_version
                      and a.class_key = any(pg_temp.dso_policy_keys(v.definition)));

-- Valori del fatto nella sua clausola: «pipeline_adherence: parziale, fuori_politica» diventa
-- «pipeline_adherence: partial, out_of_policy». Gli altri fatti con valori uguali non si toccano.
create or replace function pg_temp.dso_cond(s text) returns text language plpgsql stable as $$
declare
  r record;
begin
  if s is null or s !~* 'pipeline_adherence' then
    return s;
  end if;
  for r in select * from (values ('aderente', 'adherent'), ('parziale', 'partial'),
                                 ('fuori_politica', 'out_of_policy'), ('non_in_pipeline', 'not_on_pipeline')) v(it, en) loop
    s := regexp_replace(s,
      '(pipeline_adherence[[:space:]]*:[[:space:]]*(?:"?[[:alnum:]_]+"?[[:space:]]*,[[:space:]]*)*"?)' || r.it || '(?=["[:space:],)]|$)',
      '\1' || r.en, 'gi');
  end loop;
  return s;
end
$$;

-- Le stringhe di condizione dentro un documento JSON (stesse chiavi della riscrittura dei fatti).
create or replace function pg_temp.dso_json(j jsonb) returns jsonb language plpgsql stable as $$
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
          v := to_jsonb(pg_temp.dso_cond(v #>> '{}'));
        end if;
      else
        v := pg_temp.dso_json(v);
      end if;
      out := out || jsonb_build_object(k, v);
    end loop;
    return out;
  when 'array' then
    return coalesce((select jsonb_agg(pg_temp.dso_json(e) order by n) from jsonb_array_elements(j) with ordinality t(e, n)), '[]');
  else
    return j;
  end case;
end
$$;

-- Condizioni in colonne di testo.
update process_definitions set applies_when = pg_temp.dso_cond(applies_when) where applies_when <> pg_temp.dso_cond(applies_when);
update type_fields set visible_when = pg_temp.dso_cond(visible_when) where visible_when <> pg_temp.dso_cond(visible_when);
update org_notification_rules set when_expr = pg_temp.dso_cond(when_expr) where when_expr <> pg_temp.dso_cond(when_expr);
update webhooks set filter = pg_temp.dso_cond(filter) where filter <> pg_temp.dso_cond(filter);
update ext_change_model set condition = pg_temp.dso_cond(condition) where condition <> pg_temp.dso_cond(condition);
update waiver_classes set condition = pg_temp.dso_cond(condition) where condition <> pg_temp.dso_cond(condition);
update document_plan_rows set condition = pg_temp.dso_cond(condition) where condition <> pg_temp.dso_cond(condition);
update grc_applicability_rules set condition = pg_temp.dso_cond(condition) where condition <> pg_temp.dso_cond(condition);
update grc_effectiveness_rules set effective_when = pg_temp.dso_cond(effective_when), at_risk_when = pg_temp.dso_cond(at_risk_when)
 where effective_when <> pg_temp.dso_cond(effective_when) or at_risk_when <> pg_temp.dso_cond(at_risk_when);

-- Condizioni dentro documenti JSON. Le versioni pubblicate non si modificano: i trigger si sospendono
-- solo per questa riscrittura.
alter table process_versions disable trigger process_versions_immutable;
alter table scorecards disable trigger scorecards_immutable;
alter table requirement_catalogs disable trigger requirement_catalogs_immutable;
alter table questionnaire_templates disable trigger questionnaire_templates_immutable;

update process_versions set definition = pg_temp.dso_json(definition) where definition::text ~* 'pipeline_adherence';
update workflows set definition = pg_temp.dso_json(definition) where definition::text ~* 'pipeline_adherence';
update approval_policies set rules = pg_temp.dso_json(rules) where rules::text ~* 'pipeline_adherence';
update approval_policy_versions set rules = pg_temp.dso_json(rules) where rules::text ~* 'pipeline_adherence';
update gate_policies set rules = pg_temp.dso_json(rules) where rules::text ~* 'pipeline_adherence';
update gate_policy_versions set rules = pg_temp.dso_json(rules) where rules::text ~* 'pipeline_adherence';
update document_plan_versions set rows = pg_temp.dso_json(rows) where rows::text ~* 'pipeline_adherence';
update scorecards set criteria = pg_temp.dso_json(criteria) where criteria::text ~* 'pipeline_adherence';
update plan_templates set phases = pg_temp.dso_json(phases) where phases::text ~* 'pipeline_adherence';
update portal_entries set form = pg_temp.dso_json(form), draft = pg_temp.dso_json(draft)
 where form::text ~* 'pipeline_adherence' or draft::text ~* 'pipeline_adherence';
update requirement_catalogs set definition = pg_temp.dso_json(definition) where definition::text ~* 'pipeline_adherence';
update questionnaire_templates set definition = pg_temp.dso_json(definition) where definition::text ~* 'pipeline_adherence';
update incident_schemes set definition = pg_temp.dso_json(definition) where definition::text ~* 'pipeline_adherence';
update config_proposals set payload = pg_temp.dso_json(payload), before = pg_temp.dso_json(before), changes = pg_temp.dso_json(changes)
 where payload::text ~* 'pipeline_adherence' or before::text ~* 'pipeline_adherence' or changes::text ~* 'pipeline_adherence';

alter table process_versions enable trigger process_versions_immutable;
alter table scorecards enable trigger scorecards_immutable;
alter table requirement_catalogs enable trigger requirement_catalogs_immutable;
alter table questionnaire_templates enable trigger questionnaire_templates_immutable;
