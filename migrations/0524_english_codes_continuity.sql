-- Codici inglesi della configurazione di continuità del pacchetto di partenza:
--   - categorie d'impatto della BIA: economico → economic, normativo → regulatory,
--     reputazionale → reputational, clienti → customers;
--   - orizzonti: 1g → 1d, 3g → 3d, 1s → 1w.
-- Si riscrivono la configurazione corrente, il suo storico, le griglie delle BIA e le copie congelate
-- delle BIA approvate. Una chiave si traduce solo se la stessa configurazione non ha già la chiave
-- inglese (aggiunta a mano); la griglia segue la configurazione a cui appartiene. I nomi mostrati e la
-- versione delle impostazioni non cambiano. Si può ripetere.

drop table if exists pg_temp.continuity_key_map;
create temporary table continuity_key_map (kind text, it text, en text, primary key (kind, it)) on commit drop;
insert into continuity_key_map values
  ('categories', 'economico', 'economic'), ('categories', 'normativo', 'regulatory'),
  ('categories', 'reputazionale', 'reputational'), ('categories', 'clienti', 'customers'),
  ('horizons', '1g', '1d'), ('horizons', '3g', '3d'), ('horizons', '1s', '1w');

-- Un elenco (categories o horizons) con le chiavi tradotte.
create or replace function pg_temp.ct_list(arr jsonb, k text) returns jsonb language sql stable as $$
  select coalesce(jsonb_agg(case when m.en is not null
                                   and not exists (select 1 from jsonb_array_elements(arr) o where o ->> 'key' = m.en)
                                  then jsonb_set(e, '{key}', to_jsonb(m.en)) else e end order by n), '[]'::jsonb)
    from jsonb_array_elements(arr) with ordinality t(e, n)
    left join continuity_key_map m on m.kind = k and m.it = e ->> 'key'
$$;

create or replace function pg_temp.ct_cfg(c jsonb) returns jsonb language plpgsql stable as $$
declare
  k text;
begin
  if jsonb_typeof(c) <> 'object' then
    return c;
  end if;
  foreach k in array array['categories', 'horizons'] loop
    if jsonb_typeof(c -> k) = 'array' then
      c := jsonb_set(c, array[k], pg_temp.ct_list(c -> k, k));
    end if;
  end loop;
  return c;
end
$$;

-- La chiave di prima diventa quella inglese se la configurazione (già tradotta) ha l'inglese e non l'italiana.
create or replace function pg_temp.ct_key(k text, kind text, cfg jsonb) returns text language sql stable as $$
  select coalesce((select m.en from continuity_key_map m
                    where m.kind = ct_key.kind and m.it = ct_key.k
                      and jsonb_typeof(cfg -> ct_key.kind) = 'array'
                      and exists (select 1 from jsonb_array_elements(cfg -> ct_key.kind) e where e ->> 'key' = m.en)
                      and not exists (select 1 from jsonb_array_elements(cfg -> ct_key.kind) e where e ->> 'key' = m.it)), k)
$$;

-- Griglia categoria → orizzonte → livello con le chiavi della configurazione cfg.
create or replace function pg_temp.ct_imp(imp jsonb, cfg jsonb) returns jsonb language plpgsql stable as $$
declare
  out jsonb := '{}';
  row jsonb;
  c record;
  h record;
begin
  if jsonb_typeof(imp) <> 'object' or jsonb_typeof(cfg) <> 'object' then
    return imp;
  end if;
  for c in select key, value from jsonb_each(imp) loop
    row := c.value;
    if jsonb_typeof(row) = 'object' then
      row := '{}';
      for h in select key, value from jsonb_each(c.value) loop
        row := row || jsonb_build_object(pg_temp.ct_key(h.key, 'horizons', cfg), h.value);
      end loop;
    end if;
    out := out || jsonb_build_object(pg_temp.ct_key(c.key, 'categories', cfg), row);
  end loop;
  return out;
end
$$;

update continuity_settings set config = pg_temp.ct_cfg(config) where config <> pg_temp.ct_cfg(config);
update continuity_settings_versions set config = pg_temp.ct_cfg(config) where config <> pg_temp.ct_cfg(config);

update ext_bia b set impacts = pg_temp.ct_imp(b.impacts, s.config)
  from continuity_settings s
 where s.tenant_id = b.tenant_id and b.impacts <> pg_temp.ct_imp(b.impacts, s.config);

update bia_versions v
   set snapshot = jsonb_set(jsonb_set(v.snapshot, '{config}', pg_temp.ct_cfg(v.snapshot -> 'config')),
                            '{impacts}', pg_temp.ct_imp(v.snapshot -> 'impacts', pg_temp.ct_cfg(v.snapshot -> 'config')))
 where jsonb_typeof(v.snapshot -> 'config') = 'object' and jsonb_typeof(v.snapshot -> 'impacts') = 'object'
   and (v.snapshot -> 'config' <> pg_temp.ct_cfg(v.snapshot -> 'config')
        or v.snapshot -> 'impacts' <> pg_temp.ct_imp(v.snapshot -> 'impacts', pg_temp.ct_cfg(v.snapshot -> 'config')));
