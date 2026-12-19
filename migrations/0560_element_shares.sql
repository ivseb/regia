-- Un elemento si condivide con altre unità, a livello «vede» (read) o «collabora» (collaborate). La
-- condivisione vale per l'elemento e per tutto ciò che contiene, e per chi ha il permesso sull'unità
-- condivisa o su una sua sotto-unità. Non apre il contenitore né gli elementi accanto.
create table element_shares (
  tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
  element_id uuid not null,
  unit_id uuid not null,
  level text not null check (level in ('read', 'collaborate')),
  reason text check (reason is null or length(reason) <= 500),
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, element_id, unit_id),
  foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade,
  foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members(tenant_id, id) on delete set null (created_by)
);
create index on element_shares (tenant_id, unit_id);
create index on element_shares (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('element_shares');

-- Le unità con cui l'elemento è condiviso, direttamente o tramite un contenitore: si tengono sulla riga
-- perché la lettura degli elenchi non risalga la catena a ogni riga.
alter table elements add column shared_read uuid[] not null default '{}', add column shared_write uuid[] not null default '{}';

create function element_share_units(p_element uuid, p_write boolean) returns uuid[] language sql stable as $$
  with recursive up(id, parent_id) as (
    select id, parent_id from elements where id = p_element
    union
    select e.id, e.parent_id from elements e join up on e.id = up.parent_id
  ) select coalesce(array_agg(distinct s.unit_id), '{}') from element_shares s
    where s.element_id in (select id from up) and (not p_write or s.level = 'collaborate')
$$;

create function refresh_element_shares(p_root uuid) returns void language sql as $$
  with recursive sub(id) as (
    select p_root
    union
    select e.id from elements e join sub on e.parent_id = sub.id
  ) update elements e set shared_read = element_share_units(e.id, false), shared_write = element_share_units(e.id, true)
    from sub where e.id = sub.id
$$;

create function element_shares_changed() returns trigger language plpgsql as $$
begin
  perform refresh_element_shares(coalesce(new.element_id, old.element_id));
  return null;
end $$;
create trigger element_shares_changed after insert or update or delete on element_shares
  for each row execute function element_shares_changed();

create function inherit_element_shares() returns trigger language plpgsql as $$
begin
  if tg_op = 'INSERT' then
    select coalesce(p.shared_read, '{}'), coalesce(p.shared_write, '{}') into new.shared_read, new.shared_write
    from elements p where p.id = new.parent_id;
    new.shared_read := coalesce(new.shared_read, '{}');
    new.shared_write := coalesce(new.shared_write, '{}');
  end if;
  return new;
end $$;
create trigger inherit_element_shares before insert on elements
  for each row execute function inherit_element_shares();

create function moved_element_shares() returns trigger language plpgsql as $$
begin
  perform refresh_element_shares(new.id);
  return null;
end $$;
create trigger moved_element_shares after update of parent_id on elements
  for each row when (old.parent_id is distinct from new.parent_id) execute function moved_element_shares();

-- Le unità raggiunte da chi ha un permesso su alcune unità: quelle e le loro antenate, perché la
-- condivisione con un reparto vale anche per chi lavora in un suo team.
create function unit_reach(p_units uuid[]) returns uuid[] language sql stable as $$
  with recursive up(id, parent_id) as (
    select id, parent_id from org_units where id = any(p_units)
    union
    select u.id, u.parent_id from org_units u join up on u.id = up.parent_id
  ) select coalesce(array_agg(id), '{}') from up
$$;

drop policy unit_perimeter on elements;
create policy unit_perimeter on elements as restrictive for select using (
  (select perimeter_read_all())
  or unit_id = any ((select perimeter_units(conf_viewer(), 'element.read'))::uuid[])
  or shared_read && (select unit_reach(perimeter_units(conf_viewer(), 'element.read')))
  or (unit_id in (select id from org_units where visibility = 'open') and (select member_internal(conf_viewer())))
  or reporter_id = conf_viewer() or assignee_id = conf_viewer()
  or element_assigned(id, conf_viewer())
  or (space_id is not null and 'element.read' = any (space_access(space_id, conf_viewer())))
);
