-- Le aree di lavoro sono diventate programmi (unità di tipo programma): i nomi nel database lo dicono.
-- Tabelle, colonne, funzioni, trigger, policy, vincoli e indici passano da «area» a «programma»; la scelta in
-- testata (programma o unità) si chiama perimetro (scope_focus, app.scope_focus). Il comportamento non cambia.
alter table area_applications rename to program_applications;
alter table area_participants rename to program_participants;
alter table area_publications rename to program_publications;
alter table area_spaces rename to program_spaces;
alter table program_applications rename column area_id to program_id;
alter table program_participants rename column area_id to program_id;
alter table program_publications rename column area_id to program_id;
alter table program_spaces rename column area_id to program_id;
alter table acceptance_targets rename column area_id to program_id;
alter table shared_defects rename column area_id to program_id;
alter table elements rename column area_root_id to program_root_id;

-- Rinominate tengono l'identità: policy e trigger che le usano restano agganciati.
alter function area_privileged(uuid) rename to program_privileged;
alter function area_can_read(uuid, uuid, uuid) rename to program_can_read;
alter function area_unpublish() rename to program_unpublish;
alter function area_team_access(uuid, uuid) rename to program_team_access;
alter function area_space_access(uuid, uuid) rename to program_space_access;
alter function area_allows_edit(uuid, uuid) rename to program_allows_edit;
alter function area_notice_allowed(uuid, uuid) rename to program_notice_allowed;
alter function area_delivery_allowed(uuid, jsonb) rename to program_delivery_allowed;
alter function inherit_area_root() rename to inherit_program_root;
alter function area_focus() rename to scope_focus;
alter function area_context(uuid, uuid, boolean) rename to scope_context;
-- Le colonne restituite cambiano nome: queste due si ricreano.
drop function area_duties(uuid);
drop function acceptance_gaps(uuid);
alter trigger inherit_area_root on elements rename to inherit_program_root;
alter trigger area_unpublish on elements rename to program_unpublish;
alter policy area_visibility on elements rename to program_visibility;
alter policy area_backlog on elements rename to program_backlog;

do $$
declare r record;
begin
  for r in select conrelid::regclass::text as tbl, conname from pg_constraint
           where connamespace = 'public'::regnamespace and conname ~ 'area_(applications|participants|publications|spaces|id|root_id)' loop
    execute format('alter table %s rename constraint %I to %I', r.tbl, r.conname, replace(r.conname, 'area_', 'program_'));
  end loop;
  for r in select indexname from pg_indexes
           where schemaname = 'public' and indexname ~ 'area_(applications|participants|publications|spaces|id|root_id)' loop
    execute format('alter index %I rename to %I', r.indexname, replace(r.indexname, 'area_', 'program_'));
  end loop;
  -- Le policy che leggono la scelta in testata portano ancora il vecchio nome come alias della sottoquery.
  for r in select polrelid::regclass::text as tbl, polname, pg_get_expr(polqual, polrelid) as expr from pg_policy
           where pg_get_expr(polqual, polrelid) ~ 'AS area_focus' loop
    execute format('drop policy %I on %s', r.polname, r.tbl);
    execute format('create policy %I on %s as restrictive for select using (%s)', r.polname, r.tbl,
                   replace(r.expr, ' AS area_focus', ''));
  end loop;
end $$;

create or replace function program_duties(person uuid)
 RETURNS TABLE(program_id uuid, duty text)
 LANGUAGE sql
 STABLE
AS $$
  with live as (select * from live_programs()),
  duties as (
    select id, 'coordinate' from live where manager_id = person
    union
    select m.unit_id, 'read' from unit_members m join live on live.id = m.unit_id
    where m.member_id = person and (m.valid_to is null or m.valid_to >= current_date)
    union
    select ra.unit_id, substr(r.key, 6) from role_assignments ra
    join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key like 'unit\_%'
    join live on live.id = ra.unit_id
    where assignment_active(ra.valid_from, ra.expires_at)
      and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, person)
        or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids(person))))
  )
  select * from duties where exists (select from members m where m.id = person and m.status = 'active'
    and (m.access_until is null or m.access_until > now()))
$$;
create or replace function inherit_program_root()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
begin
 if new.parent_id is not null and new.program_root_id is null then
   select program_root_id into new.program_root_id from elements where id=new.parent_id;
 end if;
 return new;
end $$;
create or replace function program_privileged(person uuid)
 RETURNS boolean
 LANGUAGE sql
 STABLE
AS $$
  select org_privileged(person)
$$;
create or replace function program_can_read(root uuid, item uuid, person uuid)
 RETURNS boolean
 LANGUAGE sql
 STABLE
AS $$
  select person is null or program_privileged(person)
  or exists (select from program_publications p join live_programs() a on a.id = p.program_id
    where p.element_id = root
      and (a.visibility = 'open' or a.id in (select program_id from program_duties(person))
        or exists (select from program_participants x join program_duties(person) d on x.program_id = d.program_id where x.element_id = root)))
  or element_assigned(root, person) or element_assigned(item, person)
$$;
create or replace function program_unpublish()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
begin
 update program_publications set published=false,headline='',summary='',milestone=null where element_id=new.id;
 return new;
end $$;
create or replace function program_team_access(team uuid, person uuid)
 RETURNS boolean
 LANGUAGE sql
 STABLE
AS $$
 select exists(select from org_units t where t.id=team and t.kind='team' and not t.archived and
  (t.manager_id=person or exists(select from unit_members m where m.unit_id=t.id and m.member_id=person)))
 or exists(select from program_applications x join program_duties(person) d on x.program_id=d.program_id
  where x.team_id=team and d.duty='delivery')
$$;
create or replace function program_space_access(space uuid, person uuid)
 RETURNS boolean
 LANGUAGE sql
 STABLE
AS $$
 select person is null or not exists(select from org_units t join program_applications x on t.id=x.team_id where t.space_id=space)
 or program_privileged(person)
 or exists(select from org_units t where t.space_id=space and t.kind='team' and program_team_access(t.id,person))
$$;
create or replace function program_allows_edit(item uuid, person uuid)
 RETURNS boolean
 LANGUAGE sql
 STABLE
AS $$
 select exists(select from elements e where e.id=item and (e.program_root_id is null or program_privileged(person)
 or e.assignee_id=person or e.reporter_id=person or element_assigned(e.id, person)
 or (e.program_root_id is not null and element_assigned(e.program_root_id, person))
 or exists(select from program_publications p join program_duties(person) d on (d.program_id=p.program_id or exists(
 select from program_participants x where x.element_id=p.element_id and x.program_id=d.program_id))
 where p.element_id=e.program_root_id and d.duty in ('coordinate','delivery'))))
$$;
create or replace function program_notice_allowed(item uuid, person uuid)
 RETURNS boolean
 LANGUAGE sql
 STABLE
AS $$
 select exists(select from elements e where e.id=item
 and (e.program_root_id is null or program_can_read(e.program_root_id,e.id,person))
 and (e.type_id not in(select id from element_types where key in ('epic','story','bug','task','sprint'))
      or program_space_access(e.space_id,person))
 and not exists(select from shared_defects d where d.element_id=e.id and not program_team_access(d.team_id,person)
   and not program_privileged(person)))
$$;
create or replace function acceptance_gaps(anchor uuid)
 RETURNS TABLE(program_id uuid)
 LANGUAGE sql
 STABLE
AS $$
 select t.program_id from acceptance_targets t join test_sets a on a.id=t.anchor_id
 left join test_sets s on s.id=t.cycle_id and s.origin='native' and s.cycle_kind='acceptance'
    and s.project_element_id=a.project_element_id and s.application_element_id=a.application_element_id
    and lower(s.release)=lower(a.release) and s.change_number=a.change_number
 where t.anchor_id=anchor and t.mandatory and
 (s.acceptance_status is distinct from 'signed' or exists(select from acceptance_conditions c
 join test_defects d on d.id=c.defect_id where c.cycle_id=s.id and c.closed_at is null
 and (c.due_on<current_date or d.severity not in ('low','medium'))))
$$;
create or replace function program_delivery_allowed(person uuid, data jsonb)
 RETURNS boolean
 LANGUAGE sql
 STABLE
AS $$
 select case
 when data ? '_defect' then exists(
   select from shared_defects d join org_units t on t.id = d.team_id
   join elements app on app.id = d.application_id and app.deleted_at is null and app.confidential_root_id is null
   where d.element_id = (data->>'_defect')::uuid and not d.hidden
   and ((t.manager_id = person and program_team_access(t.id, person))
    or ((d.reporter_id = person or exists(select from defect_checks c where c.element_id = d.element_id and c.member_id = person))
    and exists(select from program_duties(person) a join program_applications x on x.program_id = a.program_id
       where a.program_id = d.program_id and x.application_id = d.application_id and a.duty in ('coordinate', 'business', 'test')))))
 when data ? '_test' then exists(
   select from test_set_items i join test_sets s on i.test_set_id = s.id
   join acceptance_targets t on t.cycle_id = s.id join program_duties(person) a on a.program_id = t.program_id
   join elements e on e.id = i.test_case_id and e.deleted_at is null and conf_can_see(e.confidential_root_id, person)
   where i.test_set_id = (data->>'_test')::uuid and i.assignee_id = person and a.duty in ('coordinate', 'business', 'test')
   and s.status = 'open' and s.acceptance_status not in ('requested', 'signed') and i.status not in ('passed', 'na'))
 when data ? '_condition' then exists(
   select from acceptance_conditions c join test_sets s on s.id = c.cycle_id
   join elements e on e.id = s.application_element_id and e.deleted_at is null and conf_can_see(e.confidential_root_id, person)
   where c.id = (data->>'_condition')::uuid and c.closed_at is null and s.acceptance_status = 'signed'
   and (data->>'condition') = case c.notice_level when 1 then 'soon' when 2 then 'today' when 3 then 'late' end
   and (person in (c.owner_id, c.verifier_id) or (c.notice_level = 3 and exists(
     select from acceptance_targets t join org_units w on w.id = t.program_id
     join program_duties(person) a on a.program_id = w.id and a.duty = 'coordinate'
     where t.cycle_id = c.cycle_id and w.manager_id = person))))
 else false end
$$;
create or replace function program_focus(chosen uuid, person uuid, admin_ok boolean)
 RETURNS jsonb
 LANGUAGE sql
 STABLE
AS $$
with active as materialized (
 select w.* from live_programs() w where w.id = chosen
 and (admin_ok or exists(select from program_duties(person) a where a.program_id = w.id))
), units(id) as (
 select program_units(chosen) where exists (select from active)
), roots as materialized (
 select p.element_id id from program_publications p join live_programs() w on w.id = p.program_id
 where p.program_id = chosen or exists(select from program_participants x where x.element_id = p.element_id and x.program_id = chosen)
), apps as materialized (
 select application_id id from program_applications where program_id = chosen
), teams_in_program as (
 select team_id id from program_applications where program_id = chosen
 union select triage_id from active
 union select id from org_units where kind = 'team' and id in (select id from units)
 union select ra.holder_unit_id from role_assignments ra join org_units u on u.id = ra.holder_unit_id and u.kind = 'team'
 where ra.unit_id = chosen and assignment_active(ra.valid_from, ra.expires_at)
), spaces_in_program as (
 select space_id id from org_units where kind = 'team' and not archived and id in (select id from teams_in_program)
 union select space_id from program_spaces where program_id = chosen
), cycles as (
 select s.id from test_sets s where exists(select from acceptance_targets t where t.cycle_id = s.id and t.program_id = chosen)
 or (not exists(select from acceptance_targets t where t.cycle_id = s.id)
 and (s.project_element_id in (select id from roots) or s.application_element_id in (select id from apps)))
), links as (
 select id from roots union select id from apps
 union select element_id from ext_test_case where application_id in (select id from apps)
 union select element_id from ext_security_test where project_element_id in (select id from roots) or application_ids && array(select id from apps)
 union select element_id from ext_logical_asset where owner_unit_id in (select id from units)
 union select source_id from relations where target_id in (select id from roots union all select id from apps)
 union select target_id from relations where source_id in (select id from roots union all select id from apps)
), identifiers as (
 select id from links union all select id from spaces_in_program union all select id from cycles
 union all select id from teams_in_program
 union all select id from services where application_element_id in (select id from apps)
 union all select id from changes where request_element_id in (select id from roots)
 or element_id in (select id from links)
 union all select discovery_id from discovery_publications where request_id in (select id from roots)
)
select case when exists(select from active) then jsonb_build_object(
 'scope', chosen,
 'ids', coalesce((select jsonb_object_agg(id::text, true) from identifiers where id is not null), '{}'::jsonb),
 'roots', coalesce((select jsonb_object_agg(id::text, true) from roots), '{}'::jsonb),
 'bugs', coalesce((select jsonb_object_agg(element_id::text, program_id = chosen) from shared_defects), '{}'::jsonb)
) else '{"ids":{},"roots":{},"bugs":{}}'::jsonb end
$$;
create or replace function scope_focus()
 RETURNS jsonb
 LANGUAGE sql
 STABLE
AS $$
 select nullif(current_setting('app.scope_focus',true),'')::jsonb
$$;
create or replace function scope_context(chosen uuid, person uuid, admin_ok boolean)
 RETURNS jsonb
 LANGUAGE sql
 STABLE
AS $$
  select case when exists (select from org_units where id = chosen and kind = 'program')
    then program_focus(chosen, person, admin_ok) else unit_focus(chosen) end
$$;
create or replace function unit_focus(chosen uuid)
 RETURNS jsonb
 LANGUAGE sql
 STABLE
AS $$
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
  select jsonb_build_object('scope', chosen,
    'units', coalesce((select jsonb_object_agg(id::text, true) from units), '{}'::jsonb),
    'ids', coalesce((select jsonb_object_agg(id::text, true) from identifiers where id is not null), '{}'::jsonb),
    'roots', '{}'::jsonb, 'bugs', '{}'::jsonb)
$$;
