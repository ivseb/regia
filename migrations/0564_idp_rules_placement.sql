-- L'IdP decide anche l'unità principale della persona e può dare un incarico a chi sta in un
-- gruppo: «gruppo IdP PM ⇒ ruolo PM sulla propria unità principale».

-- Il reparto come lo scrive l'IdP, e i modi alternativi di chiamare un'unità.
alter table members add column idp_department text check (idp_department is null or length(idp_department) <= 200);
alter table org_units add column idp_aliases text[] not null default '{}';
alter table tenant_idp_settings add column department_claim text not null default ''
  check (department_claim = '' or department_claim ~ '^[A-Za-z0-9_:./-]{1,100}$');
create index members_idp_department_idx on members(tenant_id, lower(idp_department)) where idp_department is not null;

-- Una mappatura porta a un gruppo di Regia oppure a un ruolo con ambito.
alter table idp_group_mappings alter column group_id drop not null,
  add column role_id uuid,
  add column scope text check (scope in ('primary_unit', 'org')),
  add foreign key (tenant_id, role_id) references roles(tenant_id, id) on delete cascade,
  add constraint idp_mapping_target check ((group_id is null) <> (role_id is null) and (role_id is null) = (scope is null));
create unique index idp_group_mappings_rule_uq on idp_group_mappings(tenant_id, idp_group_id, role_id, scope) where role_id is not null;
create index idp_group_mappings_role_idx on idp_group_mappings(tenant_id, role_id) where role_id is not null;

-- Gli incarichi dati da una regola, e quelli manuali che aspettano conferma dopo uno spostamento.
alter table role_assignments drop constraint role_assignments_origin_check;
alter table role_assignments add constraint role_assignments_origin_check
  check (origin in ('manual', 'idp', 'manager', 'system', 'idp_rule')),
  add column confirm_by date;
create index role_assignments_confirm_by_idx on role_assignments(tenant_id, confirm_by) where confirm_by is not null;

-- L'unità che corrisponde al reparto dell'IdP: prima il codice, poi un alias, poi il nome.
create function idp_match_unit(p_dept text) returns uuid language sql stable as $$
  select id from (
    select u.id, 1 as rank from org_units u where not u.archived and u.kind <> 'supplier' and lower(u.code) = lower(btrim(p_dept))
    union all
    select u.id, 2 from org_units u where not u.archived and u.kind <> 'supplier'
      and exists (select from unnest(u.idp_aliases) a where lower(btrim(a)) = lower(btrim(p_dept)))
    union all
    select u.id, 3 from org_units u where not u.archived and u.kind <> 'supplier' and lower(u.name) = lower(btrim(p_dept))
  ) x order by rank, id limit 1
$$;

-- Le mappature a un ruolo non toccano i gruppi di Regia.
create or replace function idp_reconcile(p_member uuid) returns table(group_id uuid, added boolean)
language plpgsql as $$
begin
  return query
  with desired as (
    select distinct mp.group_id from idp_group_mappings mp
    join idp_group_members igm on igm.tenant_id = mp.tenant_id and igm.idp_group_id = mp.idp_group_id
    where igm.member_id = p_member and mp.group_id is not null
  ), removed as (
    delete from group_members gm
    where gm.member_id = p_member
      and gm.group_id in (select mp.group_id from idp_group_mappings mp where mp.group_id is not null)
      and gm.group_id not in (select d.group_id from desired d)
    returning gm.group_id
  ), inserted as (
    insert into group_members (tenant_id, group_id, member_id)
    select app_tenant(), d.group_id, p_member from desired d
    where not exists (select 1 from group_members x where x.group_id = d.group_id and x.member_id = p_member)
    returning group_members.group_id
  )
  select r.group_id, false from removed r
  union all
  select i.group_id, true from inserted i;
end $$;
