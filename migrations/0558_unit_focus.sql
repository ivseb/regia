-- Il perimetro scelto in testata è un programma o un'unità qualsiasi dell'albero. Per un'unità gli elenchi
-- mostrano il lavoro della sua parte di albero: gli elementi con l'unità responsabile lì dentro, le
-- applicazioni dei suoi team con servizi, rilasci e segnalazioni, gli spazi e i cicli di test collegati.
-- Il perimetro restringe soltanto: non dà a nessuno ciò che non leggerebbe già.
alter function area_context(uuid, uuid, boolean) rename to program_focus;

create function unit_focus(chosen uuid) returns jsonb language sql stable as $$
  with recursive units(id) as (
    select id from org_units where id = chosen and kind <> 'program' and not archived
    union
    select u.id from org_units u join units t on u.parent_id = t.id where not u.archived
  ), teams as materialized (
    select id, space_id from org_units where kind = 'team' and id in (select id from units)
  ), apps as materialized (
    select element_id id from ext_application where owner_team_id in (select id from units)
  ), own as materialized (
    select id from elements where unit_id in (select id from units) and deleted_at is null
  ), identifiers as (
    select id from apps
    union all select id from teams
    union all select space_id from teams
    union all select id from services where application_element_id in (select id from apps)
    union all select id from test_sets
      where application_element_id in (select id from apps) or project_element_id in (select id from own)
    union all select id from changes
      where element_id in (select id from own union all select id from apps) or request_element_id in (select id from own)
    union all select discovery_id from discovery_publications where request_id in (select id from own)
  )
  select jsonb_build_object('area', chosen,
    'units', coalesce((select jsonb_object_agg(id::text, true) from units), '{}'::jsonb),
    'ids', coalesce((select jsonb_object_agg(id::text, true) from identifiers where id is not null), '{}'::jsonb),
    'roots', '{}'::jsonb, 'bugs', '{}'::jsonb)
$$;

create function area_context(chosen uuid, person uuid, admin_ok boolean) returns jsonb language sql stable as $$
  select case when exists (select from org_units where id = chosen and kind = 'program')
    then program_focus(chosen, person, admin_ok) else unit_focus(chosen) end
$$;

drop policy focused_elements on elements;
create policy focused_elements on elements as restrictive for select using (
  case when (select area_focus()) is null then true
  when (select area_focus()) ? 'units' then (select area_focus() -> 'units') ? unit_id::text
    or (select area_focus() -> 'ids') ? id::text or (select area_focus() -> 'ids') ? space_id::text
  when area_root_id is not null then (select area_focus() -> 'roots') ? area_root_id::text
  else coalesce(((select area_focus() -> 'bugs') ->> id::text)::boolean,
    (select area_focus() -> 'ids') ? id::text or (select area_focus() -> 'ids') ? space_id::text) end
);
