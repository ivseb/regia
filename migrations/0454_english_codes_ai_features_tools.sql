-- Codici inglesi per l'AI e l'MCP: funzioni e livelli (impostazioni e registro delle chiamate), nomi e
-- argomenti degli strumenti (proposte in sospeso e messaggi dell'assistente), fonti degli impatti
-- proposti e modelli del fornitore finto. Le funzioni di appoggio servono solo qui e si tolgono alla fine.

create function mig_ai_feature(v text) returns text language sql immutable as $$
  select case v
    when 'assistente' then 'assistant' when 'domande_grafo' then 'graph_questions' when 'riassunti' then 'summaries'
    when 'mancanze' then 'gaps' when 'bozze' then 'drafts' when 'classificazione' then 'triage'
    when 'questionari' then 'questionnaires' when 'casi_test' then 'test_cases' when 'regressione' then 'regression'
    when 'impatti' then 'impacts' when 'impatti_prova' then 'impacts_backtest' when 'story' then 'stories'
    when 'piano' then 'plan' else v end
$$;

create function mig_ai_tier(v text) returns text language sql immutable as $$
  select case v when 'rapido' then 'fast' when 'approfondito' then 'deep' else v end
$$;

create function mig_ai_tool(v text) returns text language sql immutable as $$
  select case v
    when 'cerca' then 'search' when 'leggi' then 'read' when 'crea' then 'create' when 'aggiorna' then 'update'
    when 'collega' then 'link' when 'commenta' then 'comment' when 'registra_ore' then 'log_time'
    when 'wiki_scrivi' then 'wiki_write' when 'leggi_proposte' then 'read_proposals'
    when 'proponi_casi_di_test' then 'propose_test_cases' when 'proponi_story' then 'propose_stories'
    when 'proponi_impatti' then 'propose_impacts' when 'proposte' then 'proposals' when 'conferma' then 'confirm'
    when 'rifiuta' then 'reject' else v end
$$;

-- Argomenti degli strumenti di scrittura, solo al primo livello: le chiavi dentro «campi» sono campi del tipo.
create function mig_ai_tool_arg(v text) returns text language sql immutable as $$
  select case v
    when 'elemento' then 'element' when 'testo' then 'text' when 'spazio' then 'space' when 'tipo' then 'type'
    when 'titolo' then 'title' when 'genitore' then 'parent' when 'assegnatario' then 'assignee'
    when 'responsabile' then 'manager' when 'campi' then 'fields' when 'fase' then 'phase' when 'commento' then 'comment'
    when 'versione' then 'version' when 'origine' then 'source' when 'destinazione' then 'target'
    when 'durata' then 'duration' when 'data' then 'date' when 'nota' then 'note' else v end
$$;

create function mig_ai_fake_model(v text) returns text language sql immutable as $$
  select case v when 'finto-rapido' then 'fake-fast' when 'finto-approfondito' then 'fake-deep'
    when 'finto-senza-strumenti' then 'fake-no-tools' else v end
$$;

-- Il modello registrato per le decisioni («proposta:…») e per gli strumenti del client MCP («strumento:…»).
create function mig_ai_call_model(v text) returns text language sql immutable as $$
  select case
    when v like 'strumento:%' then 'tool:' || mig_ai_tool(substr(v, 11))
    when v like 'proposta:salva_%' then 'proposal:save_' || substr(v, 16)
    when v like 'proposta:%' then 'proposal:' || case substr(v, 10)
      when 'impatto' then 'impact' when 'caso_di_test' then 'test_case' when 'cita_asset' then 'cite_asset'
      when 'regressione' then 'regression' when 'categoria_rischio' then 'risk_category'
      when 'risposta_questionario' then 'questionnaire_answer' when 'collega_evidenza' then 'link_evidence'
      when 'bozza_notifica' then 'notification_draft' else mig_ai_tool(substr(v, 10)) end
    else mig_ai_fake_model(v) end
$$;

update ai_settings set
  fast_model = mig_ai_fake_model(fast_model),
  deep_model = mig_ai_fake_model(deep_model),
  routes = (select coalesce(jsonb_object_agg(mig_ai_feature(r.key),
      case when jsonb_typeof(r.value) <> 'object' then r.value else r.value
        || case when r.value ? 'tier' then jsonb_build_object('tier', mig_ai_tier(r.value->>'tier')) else '{}'::jsonb end
        || case when r.value ? 'model' then jsonb_build_object('model', mig_ai_fake_model(r.value->>'model')) else '{}'::jsonb end
      end), '{}'::jsonb)
    from jsonb_each(routes) r)
  where jsonb_typeof(routes) = 'object';

update ai_providers set no_tools_models = array(select mig_ai_fake_model(m) from unnest(no_tools_models) m)
  where 'finto-senza-strumenti' = any(no_tools_models);

update ai_calls set feature = mig_ai_feature(feature), tier = mig_ai_tier(tier), model = mig_ai_call_model(model)
  where feature is distinct from mig_ai_feature(feature) or tier is distinct from mig_ai_tier(tier)
     or model is distinct from mig_ai_call_model(model);

update ai_proposals set
  feature = mig_ai_feature(feature),
  tool = mig_ai_tool(tool),
  input = case when jsonb_typeof(input) <> 'object' then input else
    (select coalesce(jsonb_object_agg(mig_ai_tool_arg(i.key), i.value), '{}'::jsonb) from jsonb_each(input) i) end;

update ai_messages set content = jsonb_set(content, '{tools}',
    (select coalesce(jsonb_agg(to_jsonb(mig_ai_tool(t.v)) order by t.n), '[]'::jsonb)
     from jsonb_array_elements_text(content->'tools') with ordinality t(v, n)))
  where jsonb_typeof(content->'tools') = 'array' and jsonb_array_length(content->'tools') > 0;

update impact_ai_proposals set sources = (
    select coalesce(jsonb_agg(case when jsonb_typeof(x.s) = 'object' and x.s ? 'kind' then
        jsonb_set(x.s, '{kind}', to_jsonb(case x.s->>'kind' when 'testo' then 'text' when 'catalogo' then 'catalog'
          when 'simili' then 'similar' when 'dipendenze' then 'dependencies' else x.s->>'kind' end))
      else x.s end order by x.n), '[]'::jsonb)
    from jsonb_array_elements(sources) with ordinality x(s, n))
  where jsonb_typeof(sources) = 'array' and jsonb_array_length(sources) > 0;

drop function mig_ai_call_model(text);
drop function mig_ai_fake_model(text);
drop function mig_ai_tool_arg(text);
drop function mig_ai_tool(text);
drop function mig_ai_tier(text);
drop function mig_ai_feature(text);
