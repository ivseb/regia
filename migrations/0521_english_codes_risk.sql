-- Codici inglesi per rischi, incidenti e registro delle informazioni:
--   - chiavi delle fasce delle matrici (basso, medio, alto, critico → low, medium, high, critical);
--   - chiavi dei criteri e delle tappe degli schemi di classificazione (servizi_critici → critical_services,
--     iniziale → initial, preallarme → early_warning…) e i loro rimandi nella regola dell'esito
--     («criterion.<chiave>») e nei termini delle tappe («stage:<chiave>»);
--   - i valori della perdita di dati nelle condizioni dei criteri (riservatezza → confidentiality…);
--   - i criteri negli esiti salvati delle classificazioni e le tappe delle notifiche normative già generate;
--   - le notifiche volontarie (dora_volontaria, nis2_volontaria, tappa volontaria);
--   - le chiavi delle colonne del registro delle informazioni (contratto.riferimento → contract.reference…);
--   - le proposte di matrice in attesa della seconda firma.
-- Le chiavi scelte dall'organizzazione che non vengono dal pacchetto di partenza restano come sono.

drop table if exists pg_temp.risk_band_map;
create temporary table risk_band_map (it text primary key, en text not null) on commit drop;
insert into risk_band_map values ('basso', 'low'), ('medio', 'medium'), ('alto', 'high'), ('critico', 'critical');

drop table if exists pg_temp.risk_criterion_map;
create temporary table risk_criterion_map (it text primary key, en text not null) on commit drop;
insert into risk_criterion_map values
  ('servizi_critici', 'critical_services'), ('perdita_dati', 'data_losses'), ('clienti', 'clients'),
  ('durata', 'duration'), ('diffusione', 'geographical_spread'), ('economico', 'economic_impact'),
  ('reputazione', 'reputational_impact'), ('perturbazione', 'service_disruption'),
  ('perdita_economica', 'financial_loss'), ('danni_a_terzi', 'harm_to_others');

drop table if exists pg_temp.risk_stage_map;
create temporary table risk_stage_map (it text primary key, en text not null) on commit drop;
insert into risk_stage_map values
  ('iniziale', 'initial'), ('intermedia', 'intermediate'), ('finale', 'final'),
  ('preallarme', 'early_warning'), ('notifica', 'notification'), ('volontaria', 'voluntary');

drop table if exists pg_temp.risk_column_map;
create temporary table risk_column_map (it text primary key, en text not null) on commit drop;
insert into risk_column_map values
  ('registro.lei', 'register.lei'), ('registro.nome', 'register.name'),
  ('entita.lei', 'entity.lei'), ('entita.nome', 'entity.name'), ('entita.paese', 'entity.country'),
  ('entita.tipo', 'entity.type'), ('entita.autorita', 'entity.authority'), ('entita.inclusione', 'entity.included_on'),
  ('entita.esclusione', 'entity.excluded_on'), ('entita.madre_lei', 'entity.parent_lei'), ('entita.madre_nome', 'entity.parent_name'),
  ('contratto.riferimento', 'contract.reference'), ('contratto.tipo_servizio', 'contract.service_type'),
  ('contratto.servizi', 'contract.services'), ('contratto.inizio', 'contract.start'), ('contratto.fine', 'contract.end'),
  ('contratto.preavviso_giorni', 'contract.notice_days'), ('contratto.rinnovo_automatico', 'contract.auto_renewal'),
  ('contratto.costo_annuo', 'contract.annual_cost'), ('contratto.valuta', 'contract.currency'),
  ('contratto.legge_applicabile', 'contract.governing_law'), ('contratto.ubicazione_dati', 'contract.data_locations'),
  ('contratto.ubicazione_trattamento', 'contract.processing_locations'), ('contratto.strategia_uscita', 'contract.exit_strategy'),
  ('contratto.uscita_provata', 'contract.exit_tested'),
  ('funzioni.descrizione', 'functions.description'), ('funzioni.critica', 'functions.critical'),
  ('funzioni.criticita', 'functions.criticality'),
  ('applicazioni.nomi', 'applications.names'), ('applicazioni.chiavi', 'applications.keys'),
  ('applicazioni.critiche', 'applications.critical'),
  ('fornitore.chiave', 'provider.key'), ('fornitore.nome', 'provider.name'), ('fornitore.ragione_sociale', 'provider.legal_name'),
  ('fornitore.lei', 'provider.lei'), ('fornitore.paese', 'provider.country'), ('fornitore.tipo', 'provider.type'),
  ('fornitore.intragruppo', 'provider.intragroup'), ('fornitore.sostituibilita', 'provider.substitutability'),
  ('fornitore.critico', 'provider.critical'), ('fornitore.motivo_criticita', 'provider.critical_reason'),
  ('fornitore.fase', 'provider.stage'),
  ('subfornitura.nomi', 'subcontracting.names'), ('subfornitura.servizi', 'subcontracting.services');

-- La chiave tradotta secondo una delle tabelle (o com'era).
create or replace function pg_temp.rk(tbl text, k text) returns text language plpgsql stable as $$
declare out text;
begin
  execute format('select en from %I where it = $1', tbl) into out using k;
  return coalesce(out, k);
end $$;

-- Un elenco di oggetti con «key»: la chiave tradotta secondo la tabella.
create or replace function pg_temp.rk_list(j jsonb, tbl text) returns jsonb language sql stable as $$
  select case when jsonb_typeof(j) = 'array' then
    coalesce((select jsonb_agg(case when jsonb_typeof(e) = 'object' and e ? 'key'
                                    then jsonb_set(e, '{key}', to_jsonb(pg_temp.rk(tbl, e ->> 'key'))) else e end order by n)
                from jsonb_array_elements(j) with ordinality t(e, n)), '[]')
  else j end
$$;

-- Una tappa: la chiave e i termini «stage:<chiave>».
create or replace function pg_temp.rk_stage(st jsonb) returns jsonb language plpgsql stable as $$
begin
  if jsonb_typeof(st) <> 'object' then
    return st;
  end if;
  if st ? 'key' then
    st := jsonb_set(st, '{key}', to_jsonb(pg_temp.rk('risk_stage_map', st ->> 'key')));
  end if;
  if jsonb_typeof(st -> 'due') = 'array' then
    st := jsonb_set(st, '{due}', coalesce((select jsonb_agg(case when jsonb_typeof(d) = 'object' and d ->> 'from' like 'stage:%'
                                                                 then jsonb_set(d, '{from}', to_jsonb('stage:' || pg_temp.rk('risk_stage_map', substr(d ->> 'from', 7))))
                                                                 else d end order by n)
                                             from jsonb_array_elements(st -> 'due') with ordinality t(d, n)), '[]'));
  end if;
  return st;
end $$;

-- La regola dell'esito: «criterion.<chiave>:» con la chiave tradotta.
create or replace function pg_temp.rk_when(s text) returns text language plpgsql stable as $$
declare r record;
begin
  if s is null then
    return s;
  end if;
  for r in select it, en from risk_criterion_map order by length(it) desc loop
    s := regexp_replace(s, '(^|[[:space:](!-])criterion\.' || r.it || '([[:space:]]*:)', '\1criterion.' || r.en || '\2', 'gi');
  end loop;
  return s;
end $$;

-- La condizione di un criterio: i valori della perdita di dati dopo «data_loss:».
create or replace function pg_temp.rk_cond(s text) returns text language plpgsql stable as $$
declare
  m text[];
  vals text;
begin
  if s is null or s !~* 'data_loss[[:space:]]*:' then
    return s;
  end if;
  m := regexp_match(s, '(data_loss[[:space:]]*:[[:space:]]*)([^[:space:],]+([[:space:]]*,[[:space:]]*[^[:space:],]+)*)', 'i');
  if m is null then
    return s;
  end if;
  vals := m[2];
  vals := regexp_replace(vals, '(^|,[[:space:]]*)disponibilità($|[[:space:]]*,)', '\1availability\2', 'gi');
  vals := regexp_replace(vals, '(^|,[[:space:]]*)integrità($|[[:space:]]*,)', '\1integrity\2', 'gi');
  vals := regexp_replace(vals, '(^|,[[:space:]]*)riservatezza($|[[:space:]]*,)', '\1confidentiality\2', 'gi');
  vals := regexp_replace(vals, '(^|,[[:space:]]*)autenticità($|[[:space:]]*,)', '\1authenticity\2', 'gi');
  return replace(s, m[1] || m[2], m[1] || vals);
end $$;

-- Matrici: le fasce.
update risk_matrices set score_bands = pg_temp.rk_list(score_bands, 'risk_band_map')
 where score_bands <> pg_temp.rk_list(score_bands, 'risk_band_map');

-- Proposte di matrice in attesa della seconda firma: il contenuto proposto e lo stato di prima.
update config_proposals
   set payload = case when jsonb_typeof(payload -> 'bands') = 'array'
                      then jsonb_set(payload, '{bands}', pg_temp.rk_list(payload -> 'bands', 'risk_band_map')) else payload end,
       before = case when jsonb_typeof(before -> 'bands') = 'array'
                     then jsonb_set(before, '{bands}', pg_temp.rk_list(before -> 'bands', 'risk_band_map')) else before end
 where status = 'pending' and sensitive_kind = 'risk_matrix';

-- Schemi di classificazione: criteri (chiave e condizione), regola dell'esito, tappe.
create or replace function pg_temp.rk_scheme(def jsonb) returns jsonb language plpgsql stable as $$
begin
  if jsonb_typeof(def) <> 'object' then
    return def;
  end if;
  if jsonb_typeof(def -> 'criteria') = 'array' then
    def := jsonb_set(def, '{criteria}', coalesce((select jsonb_agg(case
             when jsonb_typeof(c) <> 'object' then c
             when c ? 'condition' then jsonb_set(pg_temp.rk_list(jsonb_build_array(c), 'risk_criterion_map') -> 0,
                                                 '{condition}', to_jsonb(pg_temp.rk_cond(c ->> 'condition')))
             else pg_temp.rk_list(jsonb_build_array(c), 'risk_criterion_map') -> 0 end order by n)
           from jsonb_array_elements(def -> 'criteria') with ordinality t(c, n)), '[]'));
  end if;
  if jsonb_typeof(def -> 'when') = 'string' then
    def := jsonb_set(def, '{when}', to_jsonb(pg_temp.rk_when(def ->> 'when')));
  end if;
  if jsonb_typeof(def -> 'stages') = 'array' then
    def := jsonb_set(def, '{stages}', coalesce((select jsonb_agg(pg_temp.rk_stage(st) order by n)
                                                 from jsonb_array_elements(def -> 'stages') with ordinality t(st, n)), '[]'));
  end if;
  return def;
end $$;

update incident_schemes set definition = pg_temp.rk_scheme(definition) where definition <> pg_temp.rk_scheme(definition);

-- Esiti salvati delle classificazioni: per schema, i criteri.
create or replace function pg_temp.rk_classification(j jsonb) returns jsonb language sql stable as $$
  select case when jsonb_typeof(j) = 'object' and j <> '{}'::jsonb then
    (select jsonb_object_agg(k, case when jsonb_typeof(v -> 'criteria') = 'array'
                                     then jsonb_set(v, '{criteria}', pg_temp.rk_list(v -> 'criteria', 'risk_criterion_map')) else v end)
       from jsonb_each(j) t(k, v))
  else j end
$$;

update ext_incident set classification = pg_temp.rk_classification(classification)
 where classification <> pg_temp.rk_classification(classification);

-- Notifiche normative: schema e tappa delle volontarie, tappa e termini delle altre.
update regulatory_notifications set scheme_key = 'dora_voluntary' where scheme_key = 'dora_volontaria';
update regulatory_notifications set scheme_key = 'nis2_voluntary' where scheme_key = 'nis2_volontaria';
update regulatory_notifications set stage_key = pg_temp.rk('risk_stage_map', stage_key)
 where stage_key in (select it from risk_stage_map);
update regulatory_notifications set due_rule = pg_temp.rk_stage(due_rule)
 where jsonb_typeof(due_rule) = 'object' and due_rule <> pg_temp.rk_stage(due_rule);

-- Registro delle informazioni: le colonne scelte.
update risk_settings set register_columns = pg_temp.rk_list(register_columns, 'risk_column_map')
 where register_columns <> pg_temp.rk_list(register_columns, 'risk_column_map');
