-- Incarichi impliciti sulle unità: chi è responsabile di un'unità ha «Responsabile d'unità» su di essa
-- e sulle sotto-unità; chi ne fa parte ha il ruolo d'appartenenza dell'unità (di partenza
-- «Collaboratore» per team e programmi, nessuno per reparti, direzioni e società). Non si scrivono
-- come righe: li calcola unit_grants insieme agli incarichi espliciti e a quelli del sostituito.

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    insert into roles (tenant_id, key, name, permissions, scopes, delegable)
    select t, k, case when exists (select from tenant_language where tenant_id = t and locale = 'en') then en else it end,
      '{element.read,element.write,comment.write}', '{unit}', d
    from (values ('unit_manager', 'Responsabile d''unità', 'Unit manager', false),
      ('contributor', 'Collaboratore', 'Contributor', true)) v(k, it, en, d)
    on conflict do nothing;
  end loop;
end $$;

alter table org_units add column member_role_id uuid;
alter table org_units add constraint org_units_member_role_fk
  foreign key (tenant_id, member_role_id) references roles(tenant_id, id) on delete set null;
update org_units u set member_role_id = r.id from roles r
  where r.tenant_id = u.tenant_id and r.key = 'contributor' and u.kind in ('team', 'program');

-- Alla creazione di un team o di un programma il ruolo d'appartenenza di partenza è «Collaboratore».
create function default_member_role() returns trigger language plpgsql as $$
begin
  if new.member_role_id is null and new.kind in ('team', 'program') then
    select id into new.member_role_id from roles where tenant_id = new.tenant_id and key = 'contributor';
  end if;
  return new;
end $$;
create trigger org_units_default_member_role before insert on org_units
  for each row execute function default_member_role();

-- Ciò che la persona ha sulle unità: incarichi espliciti (di persona, dei suoi gruppi, delle sue
-- unità), quelli dati di persona a chi sostituisce per «tutto», la guida delle unità di cui è
-- responsabile e il ruolo d'appartenenza delle unità di cui fa parte.
create function unit_grants(p_person uuid) returns table (unit_id uuid, include_sub boolean, permissions text[])
language sql stable as $$
  select ra.unit_id, ra.include_sub, r.permissions from role_assignments ra
  join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  where ra.unit_id is not null and assignment_active(ra.valid_from, ra.expires_at)
    and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person)
      or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids(p_person)))
      or ra.member_id in (select substituted_members(p_person)))
  union all
  select u.id, true, r.permissions from org_units u
  join roles r on r.tenant_id = u.tenant_id and r.key = 'unit_manager'
  where u.manager_id = p_person and not u.archived
  union all
  select u.id, true, r.permissions from unit_members x
  join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id and not u.archived
  join roles r on r.tenant_id = u.tenant_id and r.id = u.member_role_id
  where x.member_id = p_person and (x.valid_to is null or x.valid_to >= current_date)
$$;

create or replace function perimeter_units(p_person uuid, p_perm text) returns uuid[] language sql stable as $$
  with recursive t(id, sub) as (
    select g.unit_id, g.include_sub from unit_grants(p_person) g
    where p_perm = any(g.permissions) and unit_scoped_permission(p_perm)
    union
    select u.id, true from org_units u join t on u.parent_id = t.id where t.sub and not u.archived
  ) select coalesce(array_agg(distinct id), '{}') from t
$$;

-- Un'unità aperta si legge da tutti gli interni, mai da fornitori ed esterni.
create function member_internal(p_person uuid) returns boolean language sql stable as $$
  select exists (select from members m where m.id = p_person and m.member_type = 'standard' and m.status = 'active')
$$;

drop policy unit_perimeter on elements;
create policy unit_perimeter on elements as restrictive for select using (
  (select perimeter_read_all())
  or unit_id = any ((select perimeter_units(conf_viewer(), 'element.read'))::uuid[])
  or (unit_id in (select id from org_units where visibility = 'open') and (select member_internal(conf_viewer())))
  or reporter_id = conf_viewer() or assignee_id = conf_viewer()
  or element_assigned(id, conf_viewer())
  or (space_id is not null and 'element.read' = any (space_access(space_id, conf_viewer())))
);
