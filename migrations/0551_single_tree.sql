-- L'organigramma è l'unico albero: i team sono unità di tipo «team» e i programmi
-- unità trasversali con scadenza. Le persone stanno nelle unità con una sola tabella.

alter table org_units drop constraint org_units_kind_check;
alter table org_units alter column kind set default 'department',
  add column space_id uuid,
  add column expires_on date,
  add foreign key (tenant_id, space_id) references spaces(tenant_id, id) on delete set null (space_id);
create index on org_units(tenant_id, space_id) where space_id is not null;

alter table members add column job_profile text check (job_profile is null or length(job_profile) <= 80);

create table unit_members (
  tenant_id uuid not null references tenants(id) on delete cascade,
  unit_id uuid not null,
  member_id uuid not null,
  is_primary boolean not null default false,
  allocation_pct smallint not null default 100 check (allocation_pct between 0 and 100),
  valid_to date,
  finance_ref boolean not null default false,
  origin text not null default 'manual' check (origin in ('manual', 'idp')),
  created_at timestamptz not null default now(),
  primary key (tenant_id, unit_id, member_id),
  foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members(tenant_id, id) on delete cascade
);
create index on unit_members(tenant_id, member_id);
create unique index unit_members_one_primary on unit_members(tenant_id, member_id) where is_primary;
select enable_tenant_rls('unit_members');

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    update org_units set kind = case kind when 'legal_entity' then 'company' when 'business_unit' then 'division'
      else 'department' end where tenant_id = t;
    insert into org_units (tenant_id, id, name, parent_id, kind, manager_id, archived, created_at, space_id)
      select tenant_id, id, name, org_unit_id, 'team', lead_id, archived, created_at, delivery_space_id
      from teams where tenant_id = t;
    update org_units u set manager_id = m.member_id
      from (select distinct on (org_unit_id) org_unit_id, member_id from org_unit_members
            where tenant_id = t and role = 'manager' order by org_unit_id, created_at) m
      where u.id = m.org_unit_id and u.manager_id is null;
    insert into unit_members (tenant_id, unit_id, member_id, finance_ref, created_at)
      select tenant_id, org_unit_id, member_id, role = 'finance_ref', created_at
      from org_unit_members where tenant_id = t and role <> 'manager'
      on conflict do nothing;
    insert into unit_members (tenant_id, unit_id, member_id, allocation_pct, valid_to)
      select tenant_id, team_id, member_id, allocation_pct, valid_to from team_members where tenant_id = t
      on conflict do nothing;
    update unit_members x set is_primary = true
      from (select distinct on (member_id) unit_id, member_id from unit_members where tenant_id = t
            order by member_id, created_at) f
      where x.unit_id = f.unit_id and x.member_id = f.member_id;
    update members m set job_profile = r.role_key
      from (select distinct on (member_id) member_id, role_key from team_members
            where tenant_id = t and role_key is not null order by member_id, allocation_pct desc) r
      where m.id = r.member_id and m.job_profile is null;
    update work_calendar_links set org_unit_id = team_id, team_id = null where tenant_id = t and team_id is not null;
  end loop;
end $$;

alter table org_units add constraint org_units_kind_check
  check (kind in ('company', 'division', 'department', 'team', 'program'));
create unique index org_units_team_name_uq on org_units(tenant_id, lower(name)) where kind = 'team';

-- Ore della settimana di un'unità: ore delle persone per l'allocazione, oggi.
create function unit_weekly_hours(p_unit uuid) returns numeric language sql stable as $$
  select coalesce(sum(m.weekly_hours * um.allocation_pct / 100.0), 0)
  from unit_members um join members m on m.id = um.member_id and m.status = 'active'
  where um.unit_id = p_unit and (um.valid_to is null or um.valid_to >= current_date)
$$;

create or replace function managed_org_units(p_member uuid) returns setof uuid language sql stable as $$
  with recursive t(id) as (
    select u.id from org_units u where u.manager_id = p_member
    union
    select o.id from org_units o join t on o.parent_id = t.id
  ) select id from t $$;

create or replace function visible_org_units(p_member uuid) returns setof uuid language sql stable as $$
  with recursive roots(id) as (
    select m.unit_id from unit_members m where m.member_id = p_member and m.finance_ref
    union
    select u.id from org_units u where u.manager_id = p_member
  ), t(id) as (
    select id from roots
    union
    select o.id from org_units o join t on o.parent_id = t.id
  ) select id from t $$;

-- Funzioni delle aree di lavoro riscritte sull'albero unico.
create or replace function area_duties(person uuid) returns table(area_id uuid, duty text)
language sql stable as $$
 with recursive live as (
    select * from work_areas where not archived and (expires_on is null or expires_on>=current_date)
 ), units(area_id,unit_id) as (
    select id,unit_id from live where unit_id is not null
    union
    select u.area_id,c.id from units u join org_units c on c.parent_id=u.unit_id
      join live a on a.id=u.area_id and a.descendants
 ), duties as (
    select id,'coordinate' from live where owner_id=person
    union select u.area_id,'read' from units u join unit_members m on m.unit_id=u.unit_id where m.member_id=person
    union select x.area_id,x.duty from area_assignments x join live a on a.id=x.area_id
      where (x.expires_on is null or x.expires_on>=current_date) and
      (x.member_id=person or x.group_id in (select member_groups(person)) or
       x.team_id in (select unit_id from unit_members where member_id=person))
 )
 select * from duties where exists(select from members m where m.id=person and m.status='active'
   and (m.access_until is null or m.access_until>now()))
$$;

create or replace function area_team_access(team uuid, person uuid) returns boolean language sql stable as $$
 select exists(select from org_units t where t.id=team and t.kind='team' and not t.archived and
  (t.manager_id=person or exists(select from unit_members m where m.unit_id=t.id and m.member_id=person)))
 or exists(select from area_applications x join area_duties(person) d on x.area_id=d.area_id
  where x.team_id=team and d.duty='delivery')
$$;

create or replace function area_space_access(space uuid,person uuid) returns boolean language sql stable as $$
 select person is null or not exists(select from org_units t join area_applications x on t.id=x.team_id where t.space_id=space)
 or area_privileged(person)
 or exists(select from org_units t where t.space_id=space and t.kind='team' and area_team_access(t.id,person))
$$;

drop policy area_backlog on elements;
create policy area_backlog on elements as restrictive for select using (
 case when space_id in (select t.space_id from org_units t join area_applications x on t.id=x.team_id)
 and type_id in(select id from element_types where key in ('epic','story','bug','task','sprint'))
 then area_space_access(space_id,conf_viewer()) or reporter_id=conf_viewer() or assignee_id=conf_viewer()
 else true end
);

create or replace function move_shared_defect() returns trigger language plpgsql as $$
begin
 update shared_defects d set team_id=t.id,ref=new.ref,revision=revision+1,updated_at=now()
 from org_units t where t.kind='team' and t.space_id=new.space_id and not t.archived and d.element_id=new.id;
 return new;
end $$;

create or replace function area_delivery_allowed(person uuid, data jsonb)
returns boolean language sql stable as $$
 select case
 when data ? '_defect' then exists(
   select from shared_defects d join org_units t on t.id=d.team_id
   join elements app on app.id=d.application_id and app.deleted_at is null and app.confidential_root_id is null
   where d.element_id=(data->>'_defect')::uuid and not d.hidden
   and ((t.manager_id=person and area_team_access(t.id,person))
    or ((d.reporter_id=person or exists(select from defect_checks c where c.element_id=d.element_id and c.member_id=person))
    and exists(select from area_duties(person) a join area_applications x on x.area_id=a.area_id
       where a.area_id=d.area_id and x.application_id=d.application_id and a.duty in ('coordinate','business','test')))))
 when data ? '_test' then exists(
   select from test_set_items i join test_sets s on i.test_set_id=s.id
   join acceptance_targets t on t.cycle_id=s.id join area_duties(person) a on a.area_id=t.area_id
   join elements e on e.id=i.test_case_id and e.deleted_at is null and conf_can_see(e.confidential_root_id,person)
   where i.test_set_id=(data->>'_test')::uuid and i.assignee_id=person and a.duty in ('coordinate','business','test')
   and s.status='open' and s.acceptance_status not in ('requested','signed') and i.status not in ('passed','na'))
 when data ? '_condition' then exists(
   select from acceptance_conditions c join test_sets s on s.id=c.cycle_id
   join elements e on e.id=s.application_element_id and e.deleted_at is null and conf_can_see(e.confidential_root_id,person)
   where c.id=(data->>'_condition')::uuid and c.closed_at is null and s.acceptance_status='signed'
   and (data->>'condition')=case c.notice_level when 1 then 'soon' when 2 then 'today' when 3 then 'late' end
   and (person in (c.owner_id,c.verifier_id) or (c.notice_level=3 and exists(
     select from acceptance_targets t join work_areas w on w.id=t.area_id
     join area_duties(person) a on a.area_id=w.id and a.duty='coordinate'
     where t.cycle_id=c.cycle_id and w.owner_id=person))))
 else false end
$$;

create or replace function area_context(chosen uuid, person uuid, admin_ok boolean)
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
 union select id from org_units where kind='team' and parent_id in (select id from units)
 union select team_id from area_assignments where area_id=chosen and team_id is not null
 and (expires_on is null or expires_on>=current_date)
), spaces_in_area as (
 select space_id id from org_units where kind='team' and not archived and id in (select id from teams_in_area)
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

-- Le tabelle sostituite e i riferimenti ai team, che ora puntano alle unità.
drop table team_members, org_unit_members;
drop table teams cascade;
alter table work_calendar_links drop column team_id,
  add constraint work_calendar_links_check check (num_nonnulls(org_unit_id, member_id) = 1);
alter table assignments add foreign key (tenant_id, team_id) references org_units(tenant_id, id) on delete restrict;
alter table ext_application add foreign key (tenant_id, owner_team_id) references org_units(tenant_id, id) on delete set null (owner_team_id);
alter table ext_impact add foreign key (tenant_id, team_id) references org_units(tenant_id, id) on delete set null (team_id);
alter table ext_work_package add foreign key (tenant_id, team_id) references org_units(tenant_id, id) on delete set null (team_id);
alter table findings add foreign key (tenant_id, team_id) references org_units(tenant_id, id) on delete set null (team_id);
alter table resource_requests add foreign key (tenant_id, team_id) references org_units(tenant_id, id) on delete set null (team_id);
alter table work_areas add foreign key (tenant_id, triage_id) references org_units(tenant_id, id);
alter table area_assignments add foreign key (tenant_id, team_id) references org_units(tenant_id, id) on delete cascade;
alter table area_applications add foreign key (tenant_id, team_id) references org_units(tenant_id, id);
alter table shared_defects add foreign key (tenant_id, team_id) references org_units(tenant_id, id);
