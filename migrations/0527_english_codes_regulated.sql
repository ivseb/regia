-- Codici inglesi del modello regolato: chiavi dei campi del progetto (nelle definizioni, nei valori degli
-- elementi, nelle formule, nelle condizioni, negli eventi delle regole e nei segnaposto dei modelli),
-- righe del piano documentale (anche nei documenti già nati), modelli di piano e classi di deroga.
-- Una chiave nuova che l'organizzazione usa già per un'altra voce lascia la voce vecchia com'è.

drop table if exists pg_temp.rg_field;
create temporary table rg_field (it text primary key, en text not null) on commit drop;
insert into rg_field (it, en) values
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

-- Si rinominano solo i campi la cui chiave nuova è libera nell'organizzazione.
drop table if exists pg_temp.rg_tfield;
create temporary table rg_tfield on commit drop as
  select f.tenant_id, m.it, m.en
    from field_defs f
    join rg_field m on m.it = f.key
   where not exists (select 1 from field_defs q where q.tenant_id = f.tenant_id and q.key = m.en);
create index on rg_tfield (tenant_id, it);

drop table if exists pg_temp.rg_row;
create temporary table rg_row (it text primary key, en text not null) on commit drop;
insert into rg_row (it, en) values
  ('analisi_funzionale', 'functional_analysis'),
  ('analisi_tecnica', 'technical_analysis'),
  ('autorizzazione_cloud', 'cloud_authorization'),
  ('chiusura_formale', 'formal_closure'),
  ('correttivo_analisi', 'corrective_analysis'),
  ('correttivo_chiusura', 'corrective_closure'),
  ('correttivo_note_rilascio', 'corrective_release_notes'),
  ('correttivo_test', 'corrective_test'),
  ('manuale_utente', 'user_manual'),
  ('note_rilascio', 'release_notes'),
  ('passaggio_consegne', 'handover'),
  ('registro_rischi_ai', 'ai_risk_register'),
  ('requisiti_business', 'business_requirements'),
  ('revisione_post_implementazione', 'post_implementation_review'),
  ('statement_architetturale', 'architecture_statement'),
  ('strategia_test', 'test_strategy'),
  ('valutazione_impatto_privacy', 'privacy_impact_assessment'),
  ('valutazione_rischio_sicurezza', 'security_risk_assessment');

-- Le chiavi dei campi nelle posizioni di chiave di una condizione («dimensione_progetto: Grande»,
-- «-metodologia: Correttiva», «project.metodologia: …» dei work package) e tra graffe.
create or replace function pg_temp.rg_cond(s text, tenant uuid) returns text language plpgsql stable as $$
declare
  r record;
begin
  if s is null or s = '' then
    return s;
  end if;
  for r in select it, en from rg_tfield where tenant_id = tenant order by length(it) desc, it loop
    s := regexp_replace(s, '(^|[[:space:](!-]|before\.|project\.)' || r.it || '([[:space:]]*:)', '\1' || r.en || '\2', 'g');
    s := regexp_replace(s, '\{([[:space:]]*)(before\.|project\.)?' || r.it || '([[:space:]]*)\}', '{\1\2' || r.en || '\3}', 'g');
  end loop;
  return s;
end
$$;

-- Segnaposto dei testi: {{dimensione_progetto}}, {{progetto.dimensione_progetto}}, {{project.…}}.
create or replace function pg_temp.rg_tpl(s text, tenant uuid) returns text language plpgsql stable as $$
declare
  r record;
begin
  if s is null or position('{{' in s) = 0 then
    return s;
  end if;
  for r in select it, en from rg_tfield where tenant_id = tenant order by length(it) desc, it loop
    s := regexp_replace(s, '\{\{([[:space:]]*)(before\.|progetto\.|project\.)?' || r.it || '([[:space:]]*)\}\}', '{{\1\2' || r.en || '\3}}', 'g');
  end loop;
  return s;
end
$$;

create or replace function pg_temp.rg_json(j jsonb, tenant uuid) returns jsonb language plpgsql stable as $$
declare
  k text;
  v jsonb;
  out jsonb := '{}';
  e text;
begin
  if j is null then
    return j;
  end if;
  case jsonb_typeof(j)
  when 'object' then
    for k, v in select * from jsonb_each(j) loop
      if jsonb_typeof(v) = 'string' then
        if k in ('condition', 'when', 'visible_when', 'applies_when', 'if', 'effective_when', 'at_risk_when') then
          v := to_jsonb(pg_temp.rg_cond(v #>> '{}', tenant));
        elsif k = 'on' and v #>> '{}' like 'change:%' then
          select en into e from rg_tfield where tenant_id = tenant and it = substr(v #>> '{}', 8);
          if e is not null then
            v := to_jsonb('change:' || e);
          end if;
        elsif k in ('value', 'message', 'text', 'title', 'comment', 'body') then
          v := to_jsonb(pg_temp.rg_tpl(v #>> '{}', tenant));
        end if;
      else
        v := pg_temp.rg_json(v, tenant);
      end if;
      out := out || jsonb_build_object(k, v);
    end loop;
    return out;
  when 'array' then
    return coalesce((select jsonb_agg(pg_temp.rg_json(x, tenant) order by n) from jsonb_array_elements(j) with ordinality t(x, n)), '[]');
  else
    return j;
  end case;
end
$$;

-- Valori dei campi negli elementi. I trigger dell'aggiornamento non servono: cambia solo il nome.
alter table elements disable trigger elements_updated;
alter table elements disable trigger change_review_fields;
-- Una funzione e non un update con join: un elemento con più campi da rinominare li cambia tutti.
create or replace function pg_temp.rg_fields(f jsonb, tenant uuid) returns jsonb language sql stable as $$
  select coalesce(jsonb_object_agg(case when m.en is not null and not f ? m.en then m.en else k end, v), '{}')
    from jsonb_each(f) t(k, v)
    left join rg_tfield m on m.tenant_id = tenant and m.it = k
$$;
update elements e set fields = pg_temp.rg_fields(e.fields, e.tenant_id)
 where jsonb_typeof(e.fields) = 'object'
   and exists (select 1 from rg_tfield m where m.tenant_id = e.tenant_id and e.fields ? m.it and not e.fields ? m.en);
alter table elements enable trigger elements_updated;
alter table elements enable trigger change_review_fields;

-- Formule dei campi calcolati: le chiavi dei campi da cui partono.
create or replace function pg_temp.rg_formula(s jsonb, tenant uuid) returns jsonb language plpgsql stable as $$
declare
  k text;
  e text;
begin
  if jsonb_typeof(s -> 'formula') <> 'object' then
    return s;
  end if;
  foreach k in array array['of', 'rows', 'cols'] loop
    select en into e from rg_tfield where tenant_id = tenant and it = s #>> array['formula', k];
    if e is not null then
      s := jsonb_set(s, array['formula', k], to_jsonb(e));
    end if;
  end loop;
  return s;
end
$$;

update field_defs set settings = pg_temp.rg_formula(settings, tenant_id)
 where jsonb_typeof(settings) = 'object' and settings <> pg_temp.rg_formula(settings, tenant_id);

-- Condizioni in colonne di testo.
update process_definitions set applies_when = pg_temp.rg_cond(applies_when, tenant_id) where applies_when <> pg_temp.rg_cond(applies_when, tenant_id);
update type_fields set visible_when = pg_temp.rg_cond(visible_when, tenant_id) where visible_when <> pg_temp.rg_cond(visible_when, tenant_id);
update org_notification_rules set when_expr = pg_temp.rg_cond(when_expr, tenant_id) where when_expr <> pg_temp.rg_cond(when_expr, tenant_id);
update webhooks set filter = pg_temp.rg_cond(filter, tenant_id) where filter <> pg_temp.rg_cond(filter, tenant_id);
update ext_change_model set condition = pg_temp.rg_cond(condition, tenant_id) where condition <> pg_temp.rg_cond(condition, tenant_id);
update waiver_classes set condition = pg_temp.rg_cond(condition, tenant_id) where condition <> pg_temp.rg_cond(condition, tenant_id);
update document_plan_rows set condition = pg_temp.rg_cond(condition, tenant_id) where condition <> pg_temp.rg_cond(condition, tenant_id);

-- Condizioni, eventi e segnaposto dentro documenti JSON. Le versioni pubblicate dei processi non si
-- modificano: il trigger si sospende solo per questa riscrittura.
alter table process_versions disable trigger process_versions_immutable;
update process_versions set definition = pg_temp.rg_json(definition, tenant_id) where definition <> pg_temp.rg_json(definition, tenant_id);
alter table process_versions enable trigger process_versions_immutable;
update workflows set definition = pg_temp.rg_json(definition, tenant_id) where definition <> pg_temp.rg_json(definition, tenant_id);
update approval_policies set rules = pg_temp.rg_json(rules, tenant_id) where rules <> pg_temp.rg_json(rules, tenant_id);
update approval_policy_versions set rules = pg_temp.rg_json(rules, tenant_id) where rules <> pg_temp.rg_json(rules, tenant_id);
update gate_policies set rules = pg_temp.rg_json(rules, tenant_id) where rules <> pg_temp.rg_json(rules, tenant_id);
update gate_policy_versions set rules = pg_temp.rg_json(rules, tenant_id) where rules <> pg_temp.rg_json(rules, tenant_id);
update plan_templates set phases = pg_temp.rg_json(phases, tenant_id) where phases <> pg_temp.rg_json(phases, tenant_id);
update kb_templates set body = pg_temp.rg_tpl(body, tenant_id) where body <> pg_temp.rg_tpl(body, tenant_id);
update type_data_locks l set data_key = m.en from rg_tfield m where m.tenant_id = l.tenant_id and l.data_key = m.it;

-- Piano documentale: righe, versioni e documenti già nati da una riga.
create or replace function pg_temp.rg_rows(r jsonb, tenant uuid) returns jsonb language sql stable as $$
  select coalesce(jsonb_agg(case when jsonb_typeof(e) = 'object' and e ? 'key' then
           jsonb_set(e, '{key}', to_jsonb(coalesce((select en from rg_row where it = e ->> 'key'), e ->> 'key')))
           else e end order by n), '[]')
    from jsonb_array_elements(pg_temp.rg_json(r, tenant)) with ordinality t(e, n)
$$;
update document_plan_versions set rows = pg_temp.rg_rows(rows, tenant_id)
 where jsonb_typeof(rows) = 'array' and rows <> pg_temp.rg_rows(rows, tenant_id);
update ext_deliverable d set plan_row_key = m.en
  from rg_row m
 where d.plan_row_key = m.it
   and not exists (select 1 from document_plan_rows q where q.tenant_id = d.tenant_id and q.key = m.en);
update document_plan_rows r set key = m.en
  from rg_row m
 where r.key = m.it
   and not exists (select 1 from document_plan_rows q where q.tenant_id = r.tenant_id and q.key = m.en);

-- Modelli di piano, anche dove un progetto o le impostazioni li citano.
drop table if exists pg_temp.rg_plan;
create temporary table rg_plan (it text primary key, en text not null) on commit drop;
insert into rg_plan (it, en) values ('cascata_sdlc', 'waterfall_sdlc'), ('correttiva', 'corrective');
drop table if exists pg_temp.rg_tplan;
create temporary table rg_tplan on commit drop as
  select p.tenant_id, m.it, m.en
    from plan_templates p
    join rg_plan m on m.it = p.key
   where not exists (select 1 from plan_templates q where q.tenant_id = p.tenant_id and q.key = m.en);
update ext_project x set template = m.en from rg_tplan m where m.tenant_id = x.tenant_id and x.template = m.it;
update project_settings s set default_template = m.en from rg_tplan m where m.tenant_id = s.tenant_id and s.default_template = m.it;
update plan_templates p set key = m.en from rg_tplan m where m.tenant_id = p.tenant_id and p.key = m.it;

-- Classi di deroga del modello regolato.
update waiver_classes w set key = m.en
  from (values ('deroga_requisito', 'requirement_waiver'), ('eccezione_vulnerabilita', 'vulnerability_exception'),
               ('piano_rimedio', 'remediation_plan')) m(it, en)
 where w.key = m.it
   and not exists (select 1 from waiver_classes q where q.tenant_id = w.tenant_id and q.key = m.en);

-- Infine le definizioni dei campi.
update field_defs f set key = m.en from rg_tfield m where m.tenant_id = f.tenant_id and f.key = m.it;
