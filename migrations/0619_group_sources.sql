-- Da dove arrivano le persone di un gruppo: scelte a mano, da un gruppo aziendale, oppure da un'unità
-- dell'organigramma. Nel terzo caso chi entra nell'unità entra nel gruppo e chi ne esce lo perde. Le appartenenze
-- all'unità si scrivono da molte parti (organigramma, team, rubrica aziendale), quindi le segue il database.
alter table groups add column source_unit_id uuid;
-- Vero: valgono anche le persone delle unità sotto.
alter table groups add column source_unit_sub boolean not null default false;
-- Tolta l'unità, le persone restano nel gruppo e tornano scelte a mano.
alter table groups add constraint groups_source_unit_fk foreign key (tenant_id, source_unit_id)
    references org_units (tenant_id, id) on delete set null (source_unit_id);
create index groups_source_unit_idx on groups (tenant_id, source_unit_id) where source_unit_id is not null;

-- Le persone di un'unità, responsabile compreso, con il giorno in cui l'appartenenza finisce.
create function group_unit_people(p_tenant uuid, p_unit uuid, p_sub boolean) returns table (member_id uuid, expires_at timestamp with time zone)
    language sql stable as $$
  with units as (
    select p_unit as id where not p_sub
    union select t from org_subtree(p_unit) t where p_sub
  ), people as (
    select um.member_id, um.valid_to from unit_members um join units on units.id = um.unit_id
    where um.tenant_id = p_tenant and (um.valid_to is null or um.valid_to >= current_date)
    union all
    select u.manager_id, null from org_units u join units on units.id = u.id where u.tenant_id = p_tenant and u.manager_id is not null and not u.archived
  )
  select p.member_id, case when bool_or(p.valid_to is null) then null else (max(p.valid_to) + 1)::timestamp with time zone end
  from people p join members m on m.tenant_id = p_tenant and m.id = p.member_id
  where m.status <> 'anonymized' and m.member_type <> 'supplier'
  group by p.member_id
$$;

-- Porta i gruppi che prendono le persone da un'unità a coincidere con l'unità: uno (p_group) o tutti, per una
-- persona (p_member) o per tutte.
create function sync_unit_groups(p_tenant uuid, p_group uuid, p_member uuid) returns void language plpgsql as $$
declare g record;
begin
  for g in select id, source_unit_id, source_unit_sub from groups
           where tenant_id = p_tenant and source_unit_id is not null and (p_group is null or id = p_group) loop
    delete from group_members gm where gm.tenant_id = p_tenant and gm.group_id = g.id and (p_member is null or gm.member_id = p_member)
      and not exists (select from group_unit_people(p_tenant, g.source_unit_id, g.source_unit_sub) p where p.member_id = gm.member_id);
    insert into group_members (tenant_id, group_id, member_id, expires_at)
    select p_tenant, g.id, p.member_id, p.expires_at from group_unit_people(p_tenant, g.source_unit_id, g.source_unit_sub) p
    where p_member is null or p.member_id = p_member
    on conflict (tenant_id, group_id, member_id) do update set expires_at = excluded.expires_at, expiry_reminded_at = null
      where group_members.expires_at is distinct from excluded.expires_at;
  end loop;
end $$;

create function unit_members_sync_groups() returns trigger language plpgsql as $$
begin
  if tg_op <> 'INSERT' then
    perform sync_unit_groups(old.tenant_id, null, old.member_id);
  end if;
  if tg_op = 'INSERT' or (tg_op = 'UPDATE' and new.member_id <> old.member_id) then
    perform sync_unit_groups(new.tenant_id, null, new.member_id);
  end if;
  return null;
end $$;
create trigger unit_members_sync_groups after insert or delete or update of unit_id, member_id, valid_to on unit_members
    for each row execute function unit_members_sync_groups();

create function org_units_sync_groups() returns trigger language plpgsql as $$
begin
  perform sync_unit_groups(new.tenant_id, null, null);
  return null;
end $$;
create trigger org_units_sync_groups after update of parent_id, manager_id, archived on org_units
    for each row when ((old.parent_id, old.manager_id, old.archived) is distinct from (new.parent_id, new.manager_id, new.archived))
    execute function org_units_sync_groups();
-- Un'unità che nasce già con un responsabile e sta sotto quella di un gruppo.
create trigger org_units_sync_groups_new after insert on org_units
    for each row when (new.manager_id is not null) execute function org_units_sync_groups();

-- I gruppi e il reparto nell'ID token possono stare dentro altri campi («realm_access.roles», «groups[].name») o in
-- un testo solo con un separatore.
alter table tenant_idp_settings drop constraint tenant_idp_settings_groups_claim_check;
alter table tenant_idp_settings add constraint tenant_idp_settings_groups_claim_check
    check (groups_claim ~ '^[][A-Za-z0-9_:./-]{1,200}$');
alter table tenant_idp_settings drop constraint tenant_idp_settings_department_claim_check;
alter table tenant_idp_settings add constraint tenant_idp_settings_department_claim_check
    check (department_claim = '' or department_claim ~ '^[][A-Za-z0-9_:./-]{1,200}$');
alter table tenant_idp_settings add column groups_separator text not null default ''
    check (groups_separator in ('', ',', ';', '|', ' '));
-- L'ultima volta che i gruppi di una persona sono arrivati in una forma che Regia non sa leggere: vuota appena
-- tornano leggibili.
alter table tenant_idp_settings add column groups_unreadable_at timestamp with time zone;

drop function idp_provisioning_targets();
create function idp_provisioning_targets() returns table (tenant_id uuid, allowed_domains text[], groups_claim text, mapped_keys text[], groups_separator text)
    language sql stable security definer set search_path to 'public', 'pg_temp' as $$
  select s.tenant_id, s.allowed_domains, s.groups_claim,
         coalesce((select array_agg(distinct lower(g.external_id)) from idp_group_mappings mp
                   join idp_groups g on g.tenant_id = mp.tenant_id and g.id = mp.idp_group_id
                   where mp.tenant_id = s.tenant_id), '{}'), s.groups_separator
  from tenant_idp_settings s join tenants t on t.id = s.tenant_id
  where s.provisioning and t.status = 'active'
$$;
revoke all on function idp_provisioning_targets() from public;
grant execute on function idp_provisioning_targets() to mytrack_app;

-- La prova dell'accesso aziendale fatta da chi amministra: che cosa ha mandato l'IdP, ridotto ai campi che possono
-- contenere gruppi. Una per persona, l'ultima.
create table idp_group_tests (
    tenant_id uuid not null references tenants (id) on delete cascade,
    member_id uuid not null,
    at timestamp with time zone not null default now(),
    -- Vuoto se l'accesso è riuscito, altrimenti il motivo.
    problem text not null default '',
    result jsonb not null default '{}',
    primary key (tenant_id, member_id),
    foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade
);
select enable_tenant_rls('idp_group_tests');
grant select, insert, update, delete on idp_group_tests to mytrack_app;
