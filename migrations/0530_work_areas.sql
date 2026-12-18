-- L'area coordina elementi esistenti. La sintesi è un testo pubblicato a parte,
-- mai un estratto automatico della scheda.
create table work_areas (
 tenant_id uuid not null references tenants(id) on delete cascade,
 id uuid not null default gen_random_uuid(),
 name text not null check(length(name) between 1 and 120),
 mode text not null check(mode in ('open','summary','restricted')),
 owner_id uuid not null,
 triage_id uuid,
 unit_id uuid,
 descendants boolean not null default false,
 expires_on date,
 revision int not null default 1,
 archived boolean not null default false,
 primary key(tenant_id,id),
 foreign key(tenant_id,owner_id) references members(tenant_id,id),
 foreign key(tenant_id,triage_id) references teams(tenant_id,id),
 foreign key(tenant_id,unit_id) references org_units(tenant_id,id)
);
create index on work_areas(tenant_id,owner_id);
create unique index on work_areas(tenant_id,lower(name)) where not archived;
select enable_tenant_rls('work_areas');

create table area_assignments (
 tenant_id uuid not null,
 id uuid not null default gen_random_uuid(),
 area_id uuid not null,
 member_id uuid,
 group_id uuid,
 team_id uuid,
 duty text not null check(duty in ('read','delivery','business','test','coordinate')),
 expires_on date,
 primary key(tenant_id,id),
 check(num_nonnulls(member_id,group_id,team_id)=1),
 foreign key(tenant_id,area_id) references work_areas(tenant_id,id) on delete cascade,
 foreign key(tenant_id,member_id) references members(tenant_id,id) on delete cascade,
 foreign key(tenant_id,group_id) references groups(tenant_id,id) on delete cascade,
 foreign key(tenant_id,team_id) references teams(tenant_id,id) on delete cascade
);
create index on area_assignments(tenant_id,member_id);
create index on area_assignments(tenant_id,area_id);
select enable_tenant_rls('area_assignments');

create table area_applications (
 tenant_id uuid not null,
 area_id uuid not null,
 application_id uuid not null,
 team_id uuid not null,
 primary key(tenant_id,area_id,application_id),
 foreign key(tenant_id,area_id) references work_areas(tenant_id,id) on delete cascade,
 foreign key(tenant_id,application_id) references elements(tenant_id,id) on delete cascade,
 foreign key(tenant_id,team_id) references teams(tenant_id,id)
);
create index on area_applications(tenant_id,application_id);
select enable_tenant_rls('area_applications');

create function area_duties(person uuid) returns table(area_id uuid,duty text)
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
    union select u.area_id,'read' from units u join org_unit_members m on m.org_unit_id=u.unit_id where m.member_id=person
    union select x.area_id,x.duty from area_assignments x join live a on a.id=x.area_id
      where (x.expires_on is null or x.expires_on>=current_date) and
      (x.member_id=person or x.group_id in (select member_groups(person)) or
       x.team_id in (select team_id from team_members where member_id=person))
 )
 select * from duties where exists(select from members m where m.id=person and m.status='active'
   and (m.access_until is null or m.access_until>now()))
$$;

create table area_publications (
 tenant_id uuid not null,
 element_id uuid not null,
 area_id uuid not null,
 headline text not null default '',
 summary text not null default '',
 milestone date,
 published boolean not null default false,
 primary key(tenant_id,element_id),
 foreign key(tenant_id,element_id) references elements(tenant_id,id) on delete cascade,
 foreign key(tenant_id,area_id) references work_areas(tenant_id,id)
);
select enable_tenant_rls('area_publications');
create table area_participants (
 tenant_id uuid not null,
 element_id uuid not null,
 area_id uuid not null,
 primary key(tenant_id,element_id,area_id),
 foreign key(tenant_id,element_id) references area_publications(tenant_id,element_id) on delete cascade,
 foreign key(tenant_id,area_id) references work_areas(tenant_id,id)
);
select enable_tenant_rls('area_participants');

-- Le liste aggregate e la ricerca leggono direttamente elements. Anche con un
-- ruolo di lettura generale devono rispettare l'ambito della radice pubblicata.
alter table elements add column area_root_id uuid;
create index on elements(tenant_id,area_root_id) where area_root_id is not null;
create function inherit_area_root() returns trigger language plpgsql as $$
begin
 if new.parent_id is not null and new.area_root_id is null then
   select area_root_id into new.area_root_id from elements where id=new.parent_id;
 end if;
 return new;
end $$;
create trigger inherit_area_root before insert or update of parent_id on elements
 for each row execute function inherit_area_root();

create function area_privileged(person uuid) returns boolean language sql stable as $$
 select exists (select from role_assignments r join roles p on p.id=r.role_id
   where r.space_id is null and p.permissions && array['*','tenant.admin','audit.read']
   and (r.member_id=person or r.group_id in (select member_groups(person))))
$$;

create function area_can_read(root uuid,item uuid,person uuid) returns boolean language sql stable as $$
 select person is null or area_privileged(person)
 or exists(select from area_publications p join work_areas a on a.id=p.area_id
    where p.element_id=root and not a.archived and (a.expires_on is null or a.expires_on>=current_date)
      and (a.mode='open' or a.id in (select area_id from area_duties(person))
        or exists(select from area_participants x join area_duties(person) d on x.area_id=d.area_id where x.element_id=root)))
 or exists(select from stakeholders sh where sh.element_id in (root,item)
    and (sh.member_id=person or sh.group_id in (select member_groups(person))))
$$;
create policy area_visibility on elements as restrictive for select
 using (case when area_root_id is null then true
    else area_can_read(area_root_id,id,conf_viewer()) end);

-- Una scheda tornata riservata non lascia la sintesi in circolazione.
create function area_unpublish() returns trigger language plpgsql as $$
begin
 update area_publications set published=false,headline='',summary='',milestone=null where element_id=new.id;
 return new;
end $$;
create trigger area_unpublish after update of confidential_root_id,deleted_at on elements
 for each row when (new.confidential_root_id is not null or new.deleted_at is not null)
 execute function area_unpublish();

-- Il diritto di eseguire un caso non comporta la scrittura generale.
do $$
declare t uuid;
begin
 for t in select id from tenants loop
  perform set_config('app.tenant_id',t::text,true);
  update roles set permissions=array_remove(permissions,'element.write') where key='tester';
 end loop;
end $$;
