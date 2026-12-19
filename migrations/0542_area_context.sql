-- Lo spazio documentale rimane autonomo. Il collegamento orienta la navigazione,
-- senza attribuire ruoli sullo spazio o concedere lettura delle pagine.
create table area_spaces (
 tenant_id uuid not null,
 area_id uuid not null,
 space_id uuid not null,
 primary key(tenant_id,area_id,space_id),
 foreign key(tenant_id,area_id) references work_areas(tenant_id,id) on delete cascade,
 foreign key(tenant_id,space_id) references spaces(tenant_id,id) on delete cascade
);
create index on area_spaces(tenant_id,space_id);
select enable_tenant_rls('area_spaces');

-- Le chiavi sono raccolte prima di installare il filtro nella transazione.
-- La radice assegnata prevale sul team, che può lavorare per più aree.
create function area_context(chosen uuid, person uuid, admin_ok boolean)
returns jsonb language sql stable as $$
with recursive active as materialized (
 select w.* from work_areas w where w.id=chosen and not archived
 and (expires_on is null or expires_on>=current_date)
 and (admin_ok or exists(select from area_duties(person) a where a.area_id=w.id))
), units(id) as (
 select unit_id from active where unit_id is not null
 union select u.id from org_units u join units p on p.id=u.parent_id
 where not u.archived and exists(select from active where descendants)
), roots as materialized (
 select p.element_id id from area_publications p join work_areas w on w.id=p.area_id
 where not w.archived and (w.expires_on is null or w.expires_on>=current_date)
 and (p.area_id=chosen or exists(select from area_participants x where x.element_id=p.element_id and x.area_id=chosen))
), apps as materialized (
 select application_id id from area_applications where area_id=chosen
), teams_in_area as (
 select team_id id from area_applications where area_id=chosen
 union select triage_id from active
 union select id from teams where org_unit_id in (select id from units)
 union select team_id from area_assignments where area_id=chosen and team_id is not null
 and (expires_on is null or expires_on>=current_date)
), spaces_in_area as (
 select delivery_space_id id from teams where not archived and id in (select id from teams_in_area)
 union select space_id from area_spaces where area_id=chosen
), cycles as (
 select s.id from test_sets s where exists(select from acceptance_targets t where t.cycle_id=s.id and t.area_id=chosen)
 or (not exists(select from acceptance_targets t where t.cycle_id=s.id)
 and (s.project_element_id in (select id from roots) or s.application_element_id in (select id from apps)))
), links as (
 select id from roots union select id from apps
 union select element_id from ext_test_case where application_id in (select id from apps)
 union select element_id from ext_security_test where project_element_id in (select id from roots) or application_ids && array(select id from apps)
 union select element_id from ext_logical_asset where owner_unit_id in (select id from units)
 union select source_id from relations where target_id in (select id from roots union all select id from apps)
 union select target_id from relations where source_id in (select id from roots union all select id from apps)
), identifiers as (
 select id from links union all select id from spaces_in_area union all select id from cycles
 union all select id from teams_in_area
 union all select id from services where application_element_id in (select id from apps)
 union all select id from changes where request_element_id in (select id from roots)
 or element_id in (select id from links)
 union all select discovery_id from discovery_publications where request_id in (select id from roots)
)
select case when exists(select from active) then jsonb_build_object(
 'area',chosen,
 'ids',coalesce((select jsonb_object_agg(id::text,true) from identifiers where id is not null),'{}'::jsonb),
 'roots',coalesce((select jsonb_object_agg(id::text,true) from roots),'{}'::jsonb),
 'bugs',coalesce((select jsonb_object_agg(element_id::text,area_id=chosen) from shared_defects),'{}'::jsonb)
) else '{"ids":{},"roots":{},"bugs":{}}'::jsonb end
$$;

-- Solo gli elenchi operativi attivano questa restrizione aggiuntiva. Nessun
-- filtro per i dettagli, le scritture, i compiti personali e la configurazione.
create function area_focus() returns jsonb language sql stable as $$
 select nullif(current_setting('app.area_focus',true),'')::jsonb
$$;

create policy focused_elements on elements as restrictive for select using (
 case when (select area_focus()) is null then true
 when area_root_id is not null then (select area_focus()->'roots') ? area_root_id::text
 else coalesce(((select area_focus()->'bugs')->>id::text)::boolean,
  (select area_focus()->'ids') ? id::text or (select area_focus()->'ids') ? space_id::text) end
);
create policy focused_cycles on test_sets as restrictive for select using (
 (select area_focus()) is null or (select area_focus()->'ids') ? id::text
);
create policy focused_services on services as restrictive for select using (
 (select area_focus()) is null or (select area_focus()->'ids') ? id::text
);
create policy focused_releases on releases as restrictive for select using (
 (select area_focus()) is null or (select area_focus()->'ids') ? service_id::text
);
create policy focused_findings on findings as restrictive for select using (
 (select area_focus()) is null or (select area_focus()->'ids') ? application_element_id::text
 or (select area_focus()->'ids') ? service_id::text
);
create policy focused_changes on changes as restrictive for select using (
 (select area_focus()) is null or (select area_focus()->'ids') ? id::text
);
create policy focused_discoveries on discoveries as restrictive for select using (
 (select area_focus()) is null or (select area_focus()->'ids') ? id::text
);
