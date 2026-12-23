-- I passaggi dei processi chiamano di nuovo il controllo delle valutazioni con il suo codice. La traduzione dei
-- codici in inglese ha rinominato il controllo («valutazioni» → «assessments») ma non i passaggi che lo citano:
-- un passaggio con un controllo che non esiste resta bloccato, quindi progetti e work package non partivano.
-- Si tocca solo una definizione che ha il controllo nuovo e non il vecchio: un controllo «valutazioni» scritto
-- dall'organizzazione resta com'è. Valgono tutte le versioni, perché gli elementi già aperti seguono la loro.
create or replace function pg_temp.assessments_gate(def jsonb) returns jsonb language sql immutable as $$
  select case
    when jsonb_typeof(def -> 'transitions') = 'array'
     and def @> '{"gates": [{"key": "assessments"}]}'
     and not def @> '{"gates": [{"key": "valutazioni"}]}'
     and def @> '{"transitions": [{"gates": ["valutazioni"]}]}'
    then jsonb_set(def, '{transitions}', (
      select jsonb_agg(case
          when not coalesce(t -> 'gates' ? 'valutazioni', false) then t
          when t -> 'gates' ? 'assessments' then jsonb_set(t, '{gates}', (t -> 'gates') - 'valutazioni')
          else jsonb_set(t, '{gates}', (
            select jsonb_agg(case when g = '"valutazioni"' then '"assessments"' else g end order by i)
              from jsonb_array_elements(t -> 'gates') with ordinality x(g, i)))
        end order by n)
        from jsonb_array_elements(def -> 'transitions') with ordinality y(t, n)))
    else def
  end
$$;

alter table process_versions disable trigger process_versions_immutable;
update process_versions set definition = pg_temp.assessments_gate(definition)
 where definition is distinct from pg_temp.assessments_gate(definition);
alter table process_versions enable trigger process_versions_immutable;

update workflows set definition = pg_temp.assessments_gate(definition)
 where definition is distinct from pg_temp.assessments_gate(definition);
