-- Un'area di lavoro diventa un'unità di tipo programma dell'unico albero, con lo stesso
-- identificativo. La regola di visibilità sta sull'unità; gli incarichi dell'area diventano
-- incarichi sul programma, con un ruolo per compito. L'unità che dava la lettura è il padre del
-- programma: chi ne fa parte (con le sotto-unità, se scelto) legge con un incarico di sistema.

alter table org_units
  add column visibility text not null default 'summary' check (visibility in ('restricted', 'summary', 'open')),
  add column triage_id uuid,
  add column revision int not null default 1,
  add foreign key (tenant_id, triage_id) references org_units (tenant_id, id);
create index on org_units (tenant_id, triage_id) where triage_id is not null;

-- Un'unità titolare può valere anche per chi sta nelle sue sotto-unità.
alter table role_assignments
  add column holder_include_sub boolean not null default false,
  add constraint ra_holder_sub check (not holder_include_sub or holder_unit_id is not null);

-- Unità della persona e loro antenate: un incarico dato a un'unità «con le sotto-unità» vale per loro.
create function member_unit_tree_ids(p_person uuid) returns setof uuid language sql stable as $$
  with recursive up(id) as (
    select member_unit_ids(p_person)
    union
    select u.parent_id from org_units u join up on u.id = up.id where u.parent_id is not null
  ) select id from up
$$;

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);

    insert into roles (tenant_id, key, name, scopes)
    select t, k, case when exists (select from tenant_language where tenant_id = t and locale = 'en') then en else it end, '{unit}'
    from (values ('unit_read', 'Lettura', 'Reading'), ('unit_delivery', 'Sviluppo', 'Delivery'),
      ('unit_business', 'Business', 'Business'), ('unit_test', 'Collaudo', 'Acceptance testing'),
      ('unit_coordinate', 'Coordinamento', 'Coordination')) v(k, it, en)
    on conflict do nothing;

    insert into org_units (tenant_id, id, name, kind, parent_id, manager_id, visibility, triage_id, expires_on, archived, revision)
    select tenant_id, id, name, 'program', unit_id, owner_id, mode, triage_id, expires_on, archived, revision from work_areas
    where tenant_id = t;

    insert into role_assignments (tenant_id, role_id, unit_id, holder_unit_id, holder_include_sub, origin)
    select a.tenant_id, r.id, a.id, a.unit_id, a.descendants, 'system'
    from work_areas a join roles r on r.tenant_id = a.tenant_id and r.key = 'unit_read'
    where a.tenant_id = t and a.unit_id is not null;

    insert into role_assignments (tenant_id, role_id, unit_id, member_id, group_id, holder_unit_id, expires_at, origin)
    select x.tenant_id, r.id, x.area_id, x.member_id, x.group_id, x.team_id,
           (x.expires_on + 1)::timestamptz, 'manual'
    from area_assignments x join roles r on r.tenant_id = x.tenant_id and r.key = 'unit_' || x.duty
    where x.tenant_id = t;
  end loop;
end $$;

alter table acceptance_targets drop constraint acceptance_targets_tenant_id_area_id_fkey,
  add foreign key (tenant_id, area_id) references org_units (tenant_id, id);
alter table area_applications drop constraint area_applications_tenant_id_area_id_fkey,
  add foreign key (tenant_id, area_id) references org_units (tenant_id, id) on delete cascade;
alter table area_participants drop constraint area_participants_tenant_id_area_id_fkey,
  add foreign key (tenant_id, area_id) references org_units (tenant_id, id);
alter table area_publications drop constraint area_publications_tenant_id_area_id_fkey,
  add foreign key (tenant_id, area_id) references org_units (tenant_id, id);
alter table area_spaces drop constraint area_spaces_tenant_id_area_id_fkey,
  add foreign key (tenant_id, area_id) references org_units (tenant_id, id) on delete cascade;
alter table shared_defects drop constraint shared_defects_tenant_id_area_id_fkey,
  add foreign key (tenant_id, area_id) references org_units (tenant_id, id);

-- Programmi in corso: non archiviati e non scaduti.
create function live_programs() returns setof org_units language sql stable as $$
  select * from org_units where kind = 'program' and not archived and (expires_on is null or expires_on >= current_date)
$$;

create or replace function area_duties(person uuid) returns table(area_id uuid, duty text) language sql stable as $$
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

create or replace function area_can_read(root uuid, item uuid, person uuid) returns boolean language sql stable as $$
  select person is null or area_privileged(person)
  or exists (select from area_publications p join live_programs() a on a.id = p.area_id
    where p.element_id = root
      and (a.visibility = 'open' or a.id in (select area_id from area_duties(person))
        or exists (select from area_participants x join area_duties(person) d on x.area_id = d.area_id where x.element_id = root)))
  or element_assigned(root, person) or element_assigned(item, person)
$$;

-- Le unità che il programma riunisce: chi ha la lettura per unità (con le sotto-unità se scelto)
-- e le unità poste sotto il programma.
create function program_units(program uuid) returns setof uuid language sql stable as $$
  with recursive t(id, sub) as (
    select ra.holder_unit_id, ra.holder_include_sub from role_assignments ra
    join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = 'unit_read'
    where ra.unit_id = program and ra.origin = 'system' and assignment_active(ra.valid_from, ra.expires_at)
    union
    select program, true
    union
    select u.id, true from org_units u join t on u.parent_id = t.id where t.sub and not u.archived
  ) select distinct id from t
$$;

create or replace function area_context(chosen uuid, person uuid, admin_ok boolean) returns jsonb language sql stable as $$
with active as materialized (
 select w.* from live_programs() w where w.id = chosen
 and (admin_ok or exists(select from area_duties(person) a where a.area_id = w.id))
), units(id) as (
 select program_units(chosen) where exists (select from active)
), roots as materialized (
 select p.element_id id from area_publications p join live_programs() w on w.id = p.area_id
 where p.area_id = chosen or exists(select from area_participants x where x.element_id = p.element_id and x.area_id = chosen)
), apps as materialized (
 select application_id id from area_applications where area_id = chosen
), teams_in_area as (
 select team_id id from area_applications where area_id = chosen
 union select triage_id from active
 union select id from org_units where kind = 'team' and id in (select id from units)
 union select ra.holder_unit_id from role_assignments ra join org_units u on u.id = ra.holder_unit_id and u.kind = 'team'
 where ra.unit_id = chosen and assignment_active(ra.valid_from, ra.expires_at)
), spaces_in_area as (
 select space_id id from org_units where kind = 'team' and not archived and id in (select id from teams_in_area)
 union select space_id from area_spaces where area_id = chosen
), cycles as (
 select s.id from test_sets s where exists(select from acceptance_targets t where t.cycle_id = s.id and t.area_id = chosen)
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
 select id from links union all select id from spaces_in_area union all select id from cycles
 union all select id from teams_in_area
 union all select id from services where application_element_id in (select id from apps)
 union all select id from changes where request_element_id in (select id from roots)
 or element_id in (select id from links)
 union all select discovery_id from discovery_publications where request_id in (select id from roots)
)
select case when exists(select from active) then jsonb_build_object(
 'area', chosen,
 'ids', coalesce((select jsonb_object_agg(id::text, true) from identifiers where id is not null), '{}'::jsonb),
 'roots', coalesce((select jsonb_object_agg(id::text, true) from roots), '{}'::jsonb),
 'bugs', coalesce((select jsonb_object_agg(element_id::text, area_id = chosen) from shared_defects), '{}'::jsonb)
) else '{"ids":{},"roots":{},"bugs":{}}'::jsonb end
$$;

create or replace function area_delivery_allowed(person uuid, data jsonb) returns boolean language sql stable as $$
 select case
 when data ? '_defect' then exists(
   select from shared_defects d join org_units t on t.id = d.team_id
   join elements app on app.id = d.application_id and app.deleted_at is null and app.confidential_root_id is null
   where d.element_id = (data->>'_defect')::uuid and not d.hidden
   and ((t.manager_id = person and area_team_access(t.id, person))
    or ((d.reporter_id = person or exists(select from defect_checks c where c.element_id = d.element_id and c.member_id = person))
    and exists(select from area_duties(person) a join area_applications x on x.area_id = a.area_id
       where a.area_id = d.area_id and x.application_id = d.application_id and a.duty in ('coordinate', 'business', 'test')))))
 when data ? '_test' then exists(
   select from test_set_items i join test_sets s on i.test_set_id = s.id
   join acceptance_targets t on t.cycle_id = s.id join area_duties(person) a on a.area_id = t.area_id
   join elements e on e.id = i.test_case_id and e.deleted_at is null and conf_can_see(e.confidential_root_id, person)
   where i.test_set_id = (data->>'_test')::uuid and i.assignee_id = person and a.duty in ('coordinate', 'business', 'test')
   and s.status = 'open' and s.acceptance_status not in ('requested', 'signed') and i.status not in ('passed', 'na'))
 when data ? '_condition' then exists(
   select from acceptance_conditions c join test_sets s on s.id = c.cycle_id
   join elements e on e.id = s.application_element_id and e.deleted_at is null and conf_can_see(e.confidential_root_id, person)
   where c.id = (data->>'_condition')::uuid and c.closed_at is null and s.acceptance_status = 'signed'
   and (data->>'condition') = case c.notice_level when 1 then 'soon' when 2 then 'today' when 3 then 'late' end
   and (person in (c.owner_id, c.verifier_id) or (c.notice_level = 3 and exists(
     select from acceptance_targets t join org_units w on w.id = t.area_id
     join area_duties(person) a on a.area_id = w.id and a.duty = 'coordinate'
     where t.cycle_id = c.cycle_id and w.manager_id = person))))
 else false end
$$;

-- Anche le unità hanno una revisione: quella da incrementare è della segnalazione.
create or replace function move_shared_defect() returns trigger language plpgsql as $$
begin
 update shared_defects d set team_id = t.id, ref = new.ref, revision = d.revision + 1, updated_at = now()
 from org_units t where t.kind = 'team' and t.space_id = new.space_id and not t.archived and d.element_id = new.id;
 return new;
end $$;

drop table area_assignments;
drop table work_areas;
