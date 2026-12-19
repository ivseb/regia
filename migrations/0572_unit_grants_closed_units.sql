-- Un'unità archiviata o arrivata alla data di fine (un programma che si chiude) non dà più nulla:
-- né gli incarichi dati su di essa né il ruolo del responsabile o dei membri. La data si guarda a
-- ogni richiesta, come quella degli incarichi.
create or replace function unit_open(p_archived boolean, p_expires date) returns boolean
language sql stable as $$ select not p_archived and (p_expires is null or p_expires >= current_date) $$;

create or replace function unit_grants(p_person uuid) returns table (unit_id uuid, include_sub boolean, permissions text[])
language sql stable as $$
  select ra.unit_id, ra.include_sub, r.permissions from role_assignments ra
  join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.unit_id and unit_open(u.archived, u.expires_on)
  where ra.unit_id is not null and assignment_active(ra.valid_from, ra.expires_at) and (select member_internal(p_person))
    and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person)
      or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids(p_person)))
      or ra.member_id in (select substituted_members(p_person)))
  union all
  select u.id, true, r.permissions from org_units u
  join roles r on r.tenant_id = u.tenant_id and r.key = 'unit_manager'
  where u.manager_id = p_person and unit_open(u.archived, u.expires_on) and (select member_internal(p_person))
  union all
  select u.id, true, r.permissions from unit_members x
  join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id and unit_open(u.archived, u.expires_on)
  join roles r on r.tenant_id = u.tenant_id and r.id = u.member_role_id
  where x.member_id = p_person and (x.valid_to is null or x.valid_to >= current_date) and (select member_internal(p_person))
$$;

-- Un incarico su un oggetto (un'applicazione affidata al team Piattaforma) con un ruolo che modifica vale per
-- l'oggetto e per ciò che contiene: chi lo tiene, di persona, per gruppo o per unità, ci lavora.
create or replace function element_assigned_can(p_element uuid, p_member uuid, p_perm text) returns boolean
language sql stable as $$
  with recursive up(id, depth) as (
    select p_element, 0
    union all
    select e.parent_id, up.depth + 1 from up join elements e on e.id = up.id where e.parent_id is not null and up.depth < 20
  )
  select (select member_internal(p_member)) and exists (
    select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
    where ra.element_id in (select id from up) and assignment_active(ra.valid_from, ra.expires_at)
      and r.permissions && array[p_perm, '*']
      and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member)
        or ra.member_id in (select substituted_members(p_member))))
$$;
