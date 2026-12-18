-- Chiavi inglesi salvate da demand, lavoro, import e conoscenza: le fasi di partenza delle campagne di
-- raccolta, il dato «periodo» bloccabile per fase, i modelli di pagina di partenza, le fasi di
-- avanzamento degli import, il modello «supporto» delle board e le pagine delle viste salvate.

-- Fasi della campagna e scadenze che le nominano.
create function pg_temp.campaign_phase(k text) returns text language sql immutable as $$
  select case k
    when 'raccolta' then 'collect'
    when 'messa_a_punto' then 'refine'
    when 'stime' then 'estimate'
    when 'consolidamento' then 'consolidate'
    else k
  end
$$;

update demand_campaign_phases p set key = pg_temp.campaign_phase(p.key)
 where p.key <> pg_temp.campaign_phase(p.key)
   and not exists (select 1 from demand_campaign_phases o
                    where o.tenant_id = p.tenant_id and o.campaign_id = p.campaign_id and o.key = pg_temp.campaign_phase(p.key));
update demand_campaign_deadlines d set phase_key = pg_temp.campaign_phase(d.phase_key)
 where d.phase_key <> pg_temp.campaign_phase(d.phase_key)
   and exists (select 1 from demand_campaign_phases p
                where p.tenant_id = d.tenant_id and p.campaign_id = d.campaign_id and p.key = pg_temp.campaign_phase(d.phase_key));

-- Dato bloccabile per fase della richiesta.
update type_data_locks l set data_key = 'period'
 where l.data_key = 'periodo'
   and not exists (select 1 from type_data_locks o where o.tenant_id = l.tenant_id and o.type_id = l.type_id and o.data_key = 'period');

-- Modelli di pagina di partenza, le pagine nate da loro e il piano documentale che li nomina.
create function pg_temp.template_key(k text) returns text language sql immutable as $$
  select case k
    when 'verbale' then 'minutes'
    when 'guida' then 'guide'
    when 'scheda_progetto' then 'project_sheet'
    else k
  end
$$;

update kb_templates t set key = pg_temp.template_key(t.key)
 where t.key <> pg_temp.template_key(t.key)
   and not exists (select 1 from kb_templates o
                    where o.tenant_id = t.tenant_id and o.space_id is not distinct from t.space_id and o.key = pg_temp.template_key(t.key));
update kb_pages set template_key = pg_temp.template_key(template_key) where template_key <> pg_temp.template_key(template_key);
update document_plan_rows set template_key = pg_temp.template_key(template_key) where template_key <> pg_temp.template_key(template_key);
update document_plan_versions v set rows = (
    select jsonb_agg(case when jsonb_typeof(e) = 'object' and jsonb_typeof(e -> 'template') = 'string'
                          then jsonb_set(e, '{template}', to_jsonb(pg_temp.template_key(e ->> 'template'))) else e end order by n)
      from jsonb_array_elements(v.rows) with ordinality t(e, n))
 where jsonb_typeof(v.rows) = 'array' and jsonb_array_length(v.rows) > 0;

-- Fase di avanzamento degli import.
create function pg_temp.import_phase(p text) returns text language sql immutable as $$
  select case p
    when 'lettura' then 'reading'
    when 'preparazione' then 'preparing'
    when 'elementi' then 'items'
    when 'collegamenti' then 'links'
    when 'commenti' then 'comments'
    when 'ore' then 'work_logs'
    when 'allegati' then 'attachments'
    when 'completato' then 'completed'
    when 'annullamento' then 'rolling_back'
    when 'annullato' then 'rolled_back'
    else p
  end
$$;

update import_runs set progress = jsonb_set(progress, '{phase}', to_jsonb(pg_temp.import_phase(progress ->> 'phase')))
 where jsonb_typeof(progress -> 'phase') = 'string' and progress ->> 'phase' <> pg_temp.import_phase(progress ->> 'phase');

-- Modello applicato alle board (le impostazioni pubblicate stanno nella vista di sistema «board:<spazio>»)
-- e alle loro bozze.
update views set settings = jsonb_set(settings, '{model}', '"support"') where system_key like 'board:%' and settings ->> 'model' = 'supporto';
update board_drafts set settings = jsonb_set(settings, '{model}', '"support"') where settings ->> 'model' = 'supporto';

-- Pagine delle viste salvate e delle viste predefinite.
create function pg_temp.view_page(p text) returns text language sql immutable as $$
  select case p
    when 'richieste' then 'requests'
    when 'impatti' then 'impacts'
    when 'applicazioni' then 'applications'
    when 'asset' then 'assets'
    when 'rischi' then 'risks'
    when 'incidenti' then 'incidents'
    when 'controlli' then 'controls'
    when 'documenti' then 'documents'
    when 'domande' then 'questions'
    else p
  end
$$;

update views set page = pg_temp.view_page(page) where page <> pg_temp.view_page(page);
update view_defaults set page = pg_temp.view_page(page) where page <> pg_temp.view_page(page);
