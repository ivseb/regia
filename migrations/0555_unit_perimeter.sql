-- Ogni elemento ha un'unità responsabile: quella indicata, altrimenti quella del contenitore,
-- altrimenti il team che lavora nello spazio. Un incarico su un'unità vale per gli elementi
-- dell'unità e, salvo «solo questa unità», delle sue sotto-unità.

alter table elements add column unit_id uuid,
  add foreign key (tenant_id, unit_id) references org_units (tenant_id, id) on delete set null (unit_id);
create index on elements (tenant_id, unit_id) where unit_id is not null;

create function element_default_unit(p_parent uuid, p_space uuid) returns uuid language sql stable as $$
  select coalesce(
    (select unit_id from elements where id = p_parent),
    (select id from org_units where kind = 'team' and space_id = p_space and not archived order by created_at limit 1))
$$;

create function inherit_element_unit() returns trigger language plpgsql as $$
begin
  if new.unit_id is null and (tg_op = 'INSERT' or new.parent_id is distinct from old.parent_id
      or new.space_id is distinct from old.space_id) then
    new.unit_id := element_default_unit(new.parent_id, new.space_id);
  end if;
  return new;
end $$;
create trigger inherit_element_unit before insert or update of parent_id, space_id on elements
  for each row execute function inherit_element_unit();

-- Riempimento: prima le radici, poi un livello alla volta, così il figlio eredita dal padre già scritto.
do $$
declare t uuid; n int;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    update elements e set unit_id = element_default_unit(null, e.space_id) where e.tenant_id = t and e.parent_id is null;
    loop
      update elements c set unit_id = p.unit_id from elements p
      where c.tenant_id = t and p.tenant_id = t and c.parent_id = p.id and c.unit_id is null and p.unit_id is not null;
      get diagnostics n = row_count;
      exit when n = 0;
    end loop;
  end loop;
end $$;

-- Permessi che non si danno mai su un'unità: amministrare e gestire gli accessi è dell'organizzazione.
create function unit_scoped_permission(p_perm text) returns boolean language sql immutable as $$
  select p_perm not in ('*', 'tenant.admin', 'access.review', 'access.import')
$$;

-- Unità coperte da un permesso per la persona: quelle degli incarichi su unità, con le sotto-unità
-- quando l'incarico le comprende.
create function perimeter_units(p_person uuid, p_perm text) returns uuid[] language sql stable as $$
  with recursive t(id, sub) as (
    select ra.unit_id, ra.include_sub from role_assignments ra
    join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
    where ra.unit_id is not null and p_perm = any(r.permissions) and unit_scoped_permission(p_perm)
      and assignment_active(ra.valid_from, ra.expires_at)
      and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person)
        or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids(p_person))))
    union
    select u.id, true from org_units u join t on u.parent_id = t.id where t.sub and not u.archived
  ) select coalesce(array_agg(distinct id), '{}') from t
$$;

-- Il permesso vale su tutta l'organizzazione (incarico d'organizzazione, anche da sostituto).
create function org_holds(p_person uuid, p_perm text) returns boolean language sql stable as $$
  select exists (select from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
    where ra.space_id is null and ra.element_id is null and ra.unit_id is null
      and assignment_active(ra.valid_from, ra.expires_at)
      and (r.permissions && array[p_perm, '*'])
      and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person)
        or (ra.member_id in (select substituted_members(p_person))
          and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import'])))
$$;

-- Chi legge per incarichi d'organizzazione, il lavoro di sistema e chi non ha incarichi di lettura su
-- unità non sono ristretti qui: decidono gli altri controlli. Chi legge solo per unità vede il suo
-- perimetro, le unità aperte e ciò in cui è coinvolto.
create function perimeter_read_all() returns boolean language sql stable as $$
  select conf_viewer() is null or org_holds(conf_viewer(), 'element.read')
    or cardinality(perimeter_units(conf_viewer(), 'element.read')) = 0
$$;

create policy unit_perimeter on elements as restrictive for select using (
  (select perimeter_read_all())
  or unit_id = any ((select perimeter_units(conf_viewer(), 'element.read'))::uuid[])
  or unit_id in (select id from org_units where visibility = 'open')
  or reporter_id = conf_viewer() or assignee_id = conf_viewer()
  or element_assigned(id, conf_viewer())
  or (space_id is not null and 'element.read' = any (space_access(space_id, conf_viewer())))
);
