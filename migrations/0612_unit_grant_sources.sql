-- L'appartenenza alla società vale nella società stessa: chi entra nell'organizzazione ci finisce da solo, e con le
-- sotto-unità comprese leggerebbe e modificherebbe il lavoro di ogni divisione. Le divisioni le aprono un incarico
-- esplicito o la responsabilità della società. Nelle altre unità l'appartenenza vale ancora sulle sotto-unità.
-- La funzione dice anche da dove arriva ogni permesso: la scheda della persona mostra le stesse righe che decidono.
create function unit_grant_sources(p_person uuid)
    returns table(unit_id uuid, include_sub boolean, permissions text[], assignment_id uuid, source text, role_id uuid)
    language sql stable
    as $$
  select ra.unit_id, ra.include_sub,
    case when u.kind = 'program' and r.key in ('unit_read', 'unit_delivery', 'unit_business', 'unit_test', 'unit_coordinate')
      then array(select p from unnest(r.permissions) p where p not in ('element.read', 'element.write', 'comment.write'))
      else r.permissions end, ra.id, 'assignment'::text, r.id
  from role_assignments ra
  join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.unit_id and unit_open(u.archived, u.expires_on)
  where ra.unit_id is not null and assignment_active(ra.valid_from, ra.expires_at) and (select member_internal(p_person))
    and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person)
      or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids(p_person)))
      or ra.member_id in (select substituted_members(p_person)))
  union all
  select u.id, true, r.permissions, null::uuid, 'manager', r.id from org_units u
  join roles r on r.tenant_id = u.tenant_id and r.key = 'unit_manager'
  where u.manager_id = p_person and unit_open(u.archived, u.expires_on) and (select member_internal(p_person))
  union all
  select u.id, u.kind <> 'company', r.permissions, null::uuid, 'membership', r.id from unit_members x
  join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id and unit_open(u.archived, u.expires_on)
  join roles r on r.tenant_id = u.tenant_id and r.id = u.member_role_id
  where x.member_id = p_person and (x.valid_to is null or x.valid_to >= current_date) and (select member_internal(p_person))
$$;

create or replace function unit_grants(p_person uuid) returns table(unit_id uuid, include_sub boolean, permissions text[])
    language sql stable
    as $$
  select s.unit_id, s.include_sub, s.permissions from unit_grant_sources(p_person) s
$$;

-- Un incarico su una Discovery o su un oggetto di configurazione non vale per tutta l'organizzazione.
create or replace function org_holds(p_person uuid, p_perm text) returns boolean
    language sql stable
    as $$
  select exists (select from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
   where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
     and assignment_active(ra.valid_from, ra.expires_at)
     and (r.permissions && array[p_perm, '*', 'tenant.admin'])
     and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person)
       or (ra.member_id in (select substituted_members(p_person))
         and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import'])))
$$;

-- Il reparto che arriva dall'identità aziendale non iscrive a un programma con lo stesso nome.
create or replace function idp_match_unit(p_dept text) returns uuid
    language sql stable
    as $$
  select id from (
    select u.id, 1 as rank from org_units u where not u.archived and u.kind not in ('supplier', 'program') and lower(u.code) = lower(btrim(p_dept))
    union all
    select u.id, 2 from org_units u where not u.archived and u.kind not in ('supplier', 'program')
      and exists (select from unnest(u.idp_aliases) a where lower(btrim(a)) = lower(btrim(p_dept)))
    union all
    select u.id, 3 from org_units u where not u.archived and u.kind not in ('supplier', 'program') and lower(u.name) = lower(btrim(p_dept))
  ) x order by rank, id limit 1
$$;
