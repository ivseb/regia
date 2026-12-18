-- Codici inglesi per il tipo di ciclo di test: nella colonna, nelle chiavi dei criteri di uscita predefiniti
-- e nei tipi richiesti dalle regole dei cancelli.

create function pg_temp.cycle_kind(v text) returns text language sql immutable as $$
  select case v when 'sistema' then 'system' when 'integrazione' then 'integration' when 'accettazione' then 'acceptance'
    when 'regressione' then 'regression' when 'prestazioni' then 'performance' when 'sicurezza' then 'security' else v end
$$;

alter table test_sets drop constraint test_sets_cycle_kind_check;
update test_sets set cycle_kind = pg_temp.cycle_kind(cycle_kind) where cycle_kind is not null;
alter table test_sets add constraint test_sets_cycle_kind_check
  check (cycle_kind is null or cycle_kind in ('system', 'integration', 'acceptance', 'regression', 'performance', 'security'));

update testing_settings set exit_defaults = (select coalesce(jsonb_object_agg(pg_temp.cycle_kind(k), v), '{}'::jsonb)
    from jsonb_each(exit_defaults) as e(k, v))
  where exit_defaults <> '{}'::jsonb;

-- Le regole dei cancelli: ogni «kinds» di una regola sui test d'accettazione.
create function pg_temp.gate_rules(rules jsonb) returns jsonb language sql immutable as $$
  select coalesce(jsonb_agg(case when r ->> 'kind' = 'acceptance' and jsonb_typeof(r -> 'params' -> 'kinds') = 'array'
      then jsonb_set(r, '{params,kinds}', (select jsonb_agg(to_jsonb(pg_temp.cycle_kind(x))) from jsonb_array_elements_text(r -> 'params' -> 'kinds') x))
      else r end order by n), '[]'::jsonb)
  from jsonb_array_elements(rules) with ordinality as t(r, n)
$$;

update gate_policies set rules = pg_temp.gate_rules(rules) where jsonb_typeof(rules) = 'array' and rules::text like '%"kinds"%';
update gate_policy_versions set rules = pg_temp.gate_rules(rules) where jsonb_typeof(rules) = 'array' and rules::text like '%"kinds"%';
