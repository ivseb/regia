-- Lo spazio tecnico e la discussione con il business hanno pubblici distinti.
create function area_team_access(team uuid, person uuid) returns boolean language sql stable as $$
 select exists(select from teams t where t.id=team and not t.archived and
  (t.lead_id=person or exists(select from team_members m where m.team_id=t.id and m.member_id=person)))
 or exists(select from area_applications x join area_duties(person) d on x.area_id=d.area_id
  where x.team_id=team and d.duty='delivery')
$$;

create function area_space_access(space uuid,person uuid) returns boolean language sql stable as $$
 select person is null or not exists(select from teams t join area_applications x on t.id=x.team_id where t.delivery_space_id=space)
 or area_privileged(person)
 or exists(select from teams t where t.delivery_space_id=space and area_team_access(t.id,person))
$$;

create table shared_defects (
 tenant_id uuid not null,
 element_id uuid not null,
 area_id uuid not null,
 application_id uuid not null,
 team_id uuid not null,
 reporter_id uuid not null,
 request_id uuid not null,
 ref text not null,
 headline text not null,
 observed text not null,
 expected text not null,
 impact text not null,
 urgency text not null,
 severity text not null check(severity in ('critical','high','medium','low')),
 origin text not null check(origin in ('production','acceptance','exploratory','delivery')),
 available_at timestamptz,
 stage text not null default 'reported' check(stage in ('reported','analysis','fixing','ready','available','verified','reopened','blocked')),
 version text not null default '',
 environment text not null default '',
 revision int not null default 1,
 updated_at timestamptz not null default now(),
 primary key(tenant_id,element_id),
 unique(tenant_id,reporter_id,request_id),
 foreign key(tenant_id,element_id) references elements(tenant_id,id) on delete cascade,
 foreign key(tenant_id,application_id) references elements(tenant_id,id),
 foreign key(tenant_id,area_id) references work_areas(tenant_id,id),
 foreign key(tenant_id,team_id) references teams(tenant_id,id),
 foreign key(tenant_id,reporter_id) references members(tenant_id,id)
);
create index on shared_defects(tenant_id,application_id);
select enable_tenant_rls('shared_defects');

create table defect_checks (
 tenant_id uuid not null,
 id uuid not null default gen_random_uuid(),
 element_id uuid not null,
 member_id uuid not null,
 item_id uuid,
 verified_at timestamptz,
 primary key(tenant_id,id),
 unique nulls not distinct(tenant_id,element_id,member_id,item_id),
 foreign key(tenant_id,element_id) references shared_defects(tenant_id,element_id) on delete cascade,
 foreign key(tenant_id,member_id) references members(tenant_id,id),
 foreign key(tenant_id,item_id) references test_set_items(tenant_id,id)
);
create index on defect_checks(tenant_id,member_id);
select enable_tenant_rls('defect_checks');

create table defect_updates (
 tenant_id uuid not null,
 id uuid not null default gen_random_uuid(),
 element_id uuid not null,
 author_id uuid not null,
 action text not null,
 message text not null,
 internal boolean not null default false,
 file_name text not null default '',
 file_hash text not null default '',
 created_at timestamptz not null default now(),
 primary key(tenant_id,id),
 foreign key(tenant_id,element_id) references shared_defects(tenant_id,element_id) on delete cascade,
 foreign key(tenant_id,author_id) references members(tenant_id,id)
);
create index on defect_updates(tenant_id,element_id);
create index on defect_updates(tenant_id,author_id);
select enable_tenant_rls('defect_updates');

-- Anche il segnalatore riceve solo la scheda condivisa, senza cronologia tecnica.
create policy technical_defect on elements as restrictive for select using (
 id not in (select element_id from shared_defects d where conf_viewer() is not null
   and not area_team_access(d.team_id,conf_viewer()) and not area_privileged(conf_viewer()))
);

-- Un cambio di posizione o di priorità non riclassifica una segnalazione.
create or replace function test_defects_follow_element() returns trigger language plpgsql as $$
declare
 st_name text;
 st_cat text;
begin
 if new.state_id is not distinct from old.state_id and new.deleted_at is not distinct from old.deleted_at
    and new.title is not distinct from old.title then return null; end if;
 if not exists(select from test_defects where tenant_id=new.tenant_id and element_id=new.id) then return null; end if;
 select o.name,o.category into st_name,st_cat from options o where o.tenant_id=new.tenant_id and o.id=new.state_id;
 update test_defects set
  open=coalesce((select d.stage<>'verified' from shared_defects d where d.element_id=new.id),
       new.deleted_at is null and coalesce(st_cat,'') not in ('done','cancelled')),
  status=left(coalesce(st_name,''),60),summary=left(new.title,300),source_updated_at=now(),updated_at=now()
 where tenant_id=new.tenant_id and element_id=new.id;
 return new;
end $$;

create function sync_shared_defect() returns trigger language plpgsql as $$
begin
 update test_defects set open=new.stage<>'verified',severity=new.severity,updated_at=now()
 where tenant_id=new.tenant_id and element_id=new.element_id;
 return new;
end $$;
create trigger sync_shared_defect after insert or update on shared_defects
 for each row execute function sync_shared_defect();

-- L'inasprimento della riservatezza sospende anche la vista condivisa.
alter table shared_defects add column hidden boolean not null default false;
create function hide_shared_defect() returns trigger language plpgsql as $$
begin
 update shared_defects set hidden=true where element_id=new.id or application_id=new.id;
 return new;
end $$;
create trigger hide_shared_defect after update of confidential_root_id,deleted_at on elements
 for each row when (new.confidential_root_id is not null or new.deleted_at is not null)
 execute function hide_shared_defect();

-- La protezione del backlog vale anche per le letture puntuali e le ricerche.
-- I casi di test seguono i permessi di collaudo. Il segnalatore può creare il
-- bug, poi la politica technical_defect lo limita alla discussione condivisa.
create policy area_backlog on elements as restrictive for select using (
 case when space_id in (select t.delivery_space_id from teams t join area_applications x on t.id=x.team_id)
 and type_id in(select id from element_types where key in ('epic','story','bug','task','sprint'))
 then area_space_access(space_id,conf_viewer()) or reporter_id=conf_viewer() or assignee_id=conf_viewer()
 else true end
);

create function move_shared_defect() returns trigger language plpgsql as $$
begin
 update shared_defects d set team_id=t.id,ref=new.ref,revision=revision+1,updated_at=now()
 from teams t where t.delivery_space_id=new.space_id and not t.archived and d.element_id=new.id;
 return new;
end $$;
create trigger move_shared_defect after update of space_id on elements
 for each row when (new.space_id is distinct from old.space_id) execute function move_shared_defect();

create function area_allows_edit(item uuid,person uuid) returns boolean language sql stable as $$
 select exists(select from elements e where e.id=item and (e.area_root_id is null or area_privileged(person)
 or e.assignee_id=person or e.reporter_id=person or exists(select from stakeholders s where s.element_id in (e.id,e.area_root_id)
 and (s.member_id=person or s.group_id in (select member_groups(person))))
 or exists(select from area_publications p join area_duties(person) d on (d.area_id=p.area_id or exists(
 select from area_participants x where x.element_id=p.element_id and x.area_id=d.area_id))
 where p.element_id=e.area_root_id and d.duty in ('coordinate','delivery'))))
$$;

-- Chi invia un avviso e chi lo riceve hanno perimetri distinti. Anche
-- l'invio in differita valuta i diritti del destinatario al momento della lettura.
create function area_notice_allowed(item uuid,person uuid) returns boolean language sql stable as $$
 select exists(select from elements e where e.id=item
 and (e.area_root_id is null or area_can_read(e.area_root_id,e.id,person))
 and (e.type_id not in(select id from element_types where key in ('epic','story','bug','task','sprint'))
      or area_space_access(e.space_id,person))
 and not exists(select from shared_defects d where d.element_id=e.id and not area_team_access(d.team_id,person)
   and not area_privileged(person)))
$$;
