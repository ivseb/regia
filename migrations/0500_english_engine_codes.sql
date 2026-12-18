-- Codici inglesi del nucleo nelle definizioni dei processi: il significato delle fasi («approvata»
-- diventa «approved»), gli eventi e i parametri che indicano una fase per significato o per categoria
-- («linked:enter:significato:esecuzione» diventa «linked:enter:meaning:execution»), le chiavi dei
-- cancelli del budget («budget_approvato» diventa «approved_budget», «budget_avvio» diventa
-- «start_budget») e il tipo delle attività del piano documentale («pianodoc» diventa «docplan»).
-- Il registro di audit non si tocca: è a catena di hash.

create temporary table meaning_map (it text primary key, en text not null) on commit drop;
insert into meaning_map (it, en) values
  ('bozza', 'draft'),
  ('inviata', 'submitted'),
  ('presa_in_carico', 'taken_on'),
  ('valutazione', 'assessment'),
  ('priorita', 'priority'),
  ('approvazione', 'approval'),
  ('approvata', 'approved'),
  ('esecuzione', 'execution'),
  ('pianificazione', 'planning'),
  ('chiusura', 'closure'),
  ('accettata', 'accepted');

create function pg_temp.ec_meaning(m text) returns text language sql stable as $$
  select coalesce((select en from meaning_map where it = m), m)
$$;

-- Una fase indicata per significato o per categoria in un evento o nel parametro «phase».
create function pg_temp.ec_ref(s text) returns text language sql stable as $$
  select case
    when s like 'significato:%' then 'meaning:' || pg_temp.ec_meaning(trim(substr(s, 13)))
    when s like 'categoria:%' then 'category:' || substr(s, 11)
    else s
  end
$$;

create function pg_temp.ec_gate(k text) returns text language sql immutable as $$
  select case k when 'budget_approvato' then 'approved_budget' when 'budget_avvio' then 'start_budget' else k end
$$;

-- I cancelli: oggetti con la chiave (definizione) o chiavi semplici (passaggi).
create function pg_temp.ec_gates(j jsonb) returns jsonb language sql stable as $$
  select coalesce(jsonb_agg(case
      when jsonb_typeof(e) = 'string' then to_jsonb(pg_temp.ec_gate(e #>> '{}'))
      when jsonb_typeof(e) = 'object' and e ? 'key' then jsonb_set(e, '{key}', to_jsonb(pg_temp.ec_gate(e ->> 'key')))
      else e end order by n), '[]')
    from jsonb_array_elements(j) with ordinality t(e, n)
$$;

create function pg_temp.ec_json(j jsonb) returns jsonb language plpgsql stable as $$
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
        if k = 'meaning' then
          v := to_jsonb(pg_temp.ec_meaning(v #>> '{}'));
        elsif k = 'on' and (v #>> '{}') like 'linked:enter:%' then
          v := to_jsonb('linked:enter:' || pg_temp.ec_ref(substr(v #>> '{}', 14)));
        elsif k = 'phase' then
          v := to_jsonb(pg_temp.ec_ref(v #>> '{}'));
        end if;
      elsif k = 'gates' and jsonb_typeof(v) = 'array' then
        v := pg_temp.ec_json(pg_temp.ec_gates(v));
      else
        v := pg_temp.ec_json(v);
      end if;
      out := out || jsonb_build_object(k, v);
    end loop;
    return out;
  when 'array' then
    return coalesce((select jsonb_agg(pg_temp.ec_json(e) order by n) from jsonb_array_elements(j) with ordinality t(e, n)), '[]');
  else
    return j;
  end case;
end
$$;

alter table process_versions disable trigger process_versions_immutable;
update process_versions set definition = pg_temp.ec_json(definition) where definition <> pg_temp.ec_json(definition);
alter table process_versions enable trigger process_versions_immutable;

update workflows set definition = pg_temp.ec_json(definition) where definition <> pg_temp.ec_json(definition);
update config_proposals set payload = pg_temp.ec_json(payload), before = pg_temp.ec_json(before), changes = pg_temp.ec_json(changes)
 where payload is distinct from pg_temp.ec_json(payload) or before is distinct from pg_temp.ec_json(before)
    or changes is distinct from pg_temp.ec_json(changes);

update activities set kind = 'docplan' where kind = 'pianodoc';
