-- Chi può creare una Discovery: di partenza chiunque può aprire una richiesta; se l'organizzazione lo preferisce,
-- solo le persone, i gruppi e i reparti scelti.
alter table discovery_config add column creator_mode text not null default 'requests'
    constraint discovery_config_creator_mode_check check (creator_mode in ('requests', 'chosen'));

create table discovery_creators (
    tenant_id uuid not null default app_tenant() references tenants (id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    member_id uuid,
    group_id uuid,
    holder_unit_id uuid,
    primary key (tenant_id, id),
    constraint discovery_creators_holder check (num_nonnulls(member_id, group_id, holder_unit_id) = 1),
    foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade,
    foreign key (tenant_id, group_id) references groups (tenant_id, id) on delete cascade,
    foreign key (tenant_id, holder_unit_id) references org_units (tenant_id, id) on delete cascade
);
create unique index discovery_creators_member_idx on discovery_creators (tenant_id, member_id) where member_id is not null;
create unique index discovery_creators_group_idx on discovery_creators (tenant_id, group_id) where group_id is not null;
create unique index discovery_creators_unit_idx on discovery_creators (tenant_id, holder_unit_id) where holder_unit_id is not null;
select enable_tenant_rls('discovery_creators');
grant select, insert, update, delete on discovery_creators to mytrack_app;

-- Dove le persone erano già state scelte, o ci sono già Discovery, non cambia niente finché l'amministratore non decide.
insert into discovery_config (tenant_id) select distinct d.tenant_id from discoveries d on conflict do nothing;
update discovery_config c set creator_mode = 'chosen'
where cardinality(c.creators) > 0 or exists (select from discoveries d where d.tenant_id = c.tenant_id);
insert into discovery_creators (tenant_id, member_id)
select distinct c.tenant_id, m.id from discovery_config c join members m on m.tenant_id = c.tenant_id and m.id = any (c.creators);
alter table discovery_config drop column creators;

-- p_requests dice se la persona può aprire una richiesta: lo decidono i permessi, che il database non conosce.
create function discovery_can_create(p_member uuid, p_requests boolean) returns boolean
    language sql stable set search_path to 'public', 'pg_temp' as $$
  select case when coalesce((select creator_mode from discovery_config where tenant_id = app_tenant()), 'requests') = 'requests' then p_requests
    else exists (select from discovery_creators c where c.tenant_id = app_tenant()
      and assignment_held(c.member_id, c.group_id, c.holder_unit_id, p_member)) end
$$;
