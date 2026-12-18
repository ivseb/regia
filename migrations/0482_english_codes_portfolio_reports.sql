-- Chiavi inglesi della scorecard di portafoglio, dei pannelli del cruscotto e delle misure degli indicatori.
-- La scorecard «portafoglio» diventa «portfolio» (anche come valore di partenza della colonna); il cruscotto
-- salvato da ciascuno si chiama «portfolio» e i suoi pannelli hanno chiavi inglesi; negli indicatori
-- cambiano i nomi delle misure e dei loro parametri, non le chiavi degli indicatori, che sono
-- dell'organizzazione.

alter table scorecards disable trigger scorecards_immutable;
update scorecards set key = 'portfolio' where key = 'portafoglio';
alter table scorecards enable trigger scorecards_immutable;
alter table scorecards alter column key set default 'portfolio';

-- Pannelli del cruscotto: un elenco di {key, label, visible} per persona.
create function pg_temp.panel_key(k text) returns text language sql immutable as $$
  select case k
    when 'fasi' then 'phases'
    when 'ritardi' then 'late'
    when 'normativi' then 'regulatory'
    when 'semafori' then 'rag'
    when 'valutazioni' then 'reviews'
    when 'carico' then 'load'
    when 'unita' then 'units'
    else k
  end
$$;

update dashboards set name = 'portfolio' where name = 'portafoglio' and owner_id is not null;
update dashboards set layout = (
    select jsonb_agg(case when jsonb_typeof(e) = 'object' and e ? 'key'
                          then jsonb_set(e, '{key}', to_jsonb(pg_temp.panel_key(e ->> 'key'))) else e end order by n)
      from jsonb_array_elements(layout) with ordinality t(e, n))
 where name = 'portfolio' and jsonb_typeof(layout) = 'array' and jsonb_array_length(layout) > 0;

-- Misure degli indicatori: {measure, params}.
create function pg_temp.measure_name(m text) returns text language sql immutable as $$
  select case m
    when 'elementi' then 'elements'
    when 'celle_requisiti' then 'requirement_cells'
    when 'rilasci_produzione' then 'production_releases'
    when 'applicazioni' then 'applications'
    else m
  end
$$;

create function pg_temp.measure_param(p text) returns text language sql immutable as $$
  select case p
    when 'rilavorate' then 'reworked'
    when 'con_incidente' then 'with_incident'
    when 'giorni' then 'days'
    when 'con_ruolo' then 'with_role'
    when 'criticita' then 'criticality'
    when 'con_valutazione' then 'with_review'
    else p
  end
$$;

create function pg_temp.measure_json(j jsonb) returns jsonb language sql immutable as $$
  select case
    when j is null or jsonb_typeof(j) <> 'object' then j
    else j
      || case when j ? 'measure' then jsonb_build_object('measure', pg_temp.measure_name(j ->> 'measure')) else '{}' end
      || case when jsonb_typeof(j -> 'params') = 'object'
              then jsonb_build_object('params', (select coalesce(jsonb_object_agg(pg_temp.measure_param(k), v), '{}')
                                                   from jsonb_each(j -> 'params') e(k, v)))
              else '{}' end
  end
$$;

update indicators set numerator = pg_temp.measure_json(numerator), denominator = pg_temp.measure_json(denominator)
 where numerator is distinct from pg_temp.measure_json(numerator) or denominator is distinct from pg_temp.measure_json(denominator);
