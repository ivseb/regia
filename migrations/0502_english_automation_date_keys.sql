-- Chiavi inglesi delle date a cui si legano le regole a tempo: «at:scadenza:-30» diventa
-- «at:due:-30», «at:inizio:…» diventa «at:start:…» e «at:campo.<chiave>:…» diventa
-- «at:field.<chiave>:…». Le date offerte dai moduli hanno chiavi loro e restano.
-- Lo storico delle esecuzioni (rule_runs.event) resta com'era: dice che cosa scattò allora.

create function pg_temp.ad_event(s text) returns text language sql immutable as $$
  select case
    when s ~ '^at:scadenza(:|$)' then regexp_replace(s, '^at:scadenza', 'at:due')
    when s ~ '^at:inizio(:|$)' then regexp_replace(s, '^at:inizio', 'at:start')
    when s ~ '^at:campo\.' then regexp_replace(s, '^at:campo\.', 'at:field.')
    else s
  end
$$;

create function pg_temp.ad_json(j jsonb) returns jsonb language plpgsql immutable as $$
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
      if k = 'on' and jsonb_typeof(v) = 'string' then
        v := to_jsonb(pg_temp.ad_event(v #>> '{}'));
      elsif jsonb_typeof(v) in ('object', 'array') then
        v := pg_temp.ad_json(v);
      end if;
      out := out || jsonb_build_object(k, v);
    end loop;
    return out;
  when 'array' then
    return coalesce((select jsonb_agg(pg_temp.ad_json(e) order by n) from jsonb_array_elements(j) with ordinality t(e, n)), '[]');
  else
    return j;
  end case;
end
$$;

-- Le versioni pubblicate sono immutabili: il trigger si sospende solo per questa riscrittura.
alter table process_versions disable trigger process_versions_immutable;
update process_versions set definition = pg_temp.ad_json(definition) where definition <> pg_temp.ad_json(definition);
alter table process_versions enable trigger process_versions_immutable;

update workflows set definition = pg_temp.ad_json(definition) where definition <> pg_temp.ad_json(definition);
update config_proposals set payload = pg_temp.ad_json(payload), before = pg_temp.ad_json(before), changes = pg_temp.ad_json(changes)
 where payload is distinct from pg_temp.ad_json(payload) or before is distinct from pg_temp.ad_json(before)
    or changes is distinct from pg_temp.ad_json(changes);
