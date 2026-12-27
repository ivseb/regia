-- Tre regole di lettura che prima non coincidevano con ciò che la persona apre davvero.

-- 1. Il revisore legge e basta. L'appartenenza alla società gli dava anche la modifica di ciò che è della società:
--    dall'appartenenza gli resta la lettura, finché un ruolo sull'organizzazione non gli dà la modifica.
create function member_only_reviews(p_person uuid) returns boolean
    language sql stable
    as $$
  select exists (select from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
      where r.key in ('auditor', 'external_reviewer')
        and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
        and assignment_active(ra.valid_from, ra.expires_at)
        and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person))
    and not org_holds(p_person, 'element.write')
$$;

create or replace function unit_grant_sources(p_person uuid)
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
  select u.id, u.kind <> 'company',
    case when (select member_only_reviews(p_person)) then array(select p from unnest(r.permissions) p where p = 'element.read')
      else r.permissions end, null::uuid, 'membership', r.id from unit_members x
  join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id and unit_open(u.archived, u.expires_on)
  join roles r on r.tenant_id = u.tenant_id and r.id = u.member_role_id
  where x.member_id = p_person and (x.valid_to is null or x.valid_to >= current_date) and (select member_internal(p_person))
$$;

-- 2. Il reparto che ha chiesto una richiesta la legge anche quando ne risponde un altro. Solo lettura, e non se la
--    richiesta è riservata: lì decide l'elenco delle persone.
create or replace function element_share_units(p_element uuid, p_write boolean) returns uuid[]
    language sql stable
    as $$
  with recursive up(id, parent_id, confidential) as (
    select id, parent_id, confidential_root_id is not null from elements where id = p_element
    union
    select e.id, e.parent_id, e.confidential_root_id is not null from elements e join up on e.id = up.parent_id
  ), units(unit_id) as (
    select s.unit_id from element_shares s
    where s.element_id in (select id from up) and (not p_write or s.level = 'collaborate')
    union
    select d.requesting_unit_id from ext_demand d
    where not p_write and d.element_id in (select id from up) and d.requesting_unit_id is not null
      and not (select bool_or(confidential) from up)
  ) select coalesce(array_agg(distinct unit_id), '{}') from units
$$;

create function requesting_unit_changed() returns trigger
    language plpgsql
    as $$
begin
  perform refresh_element_shares(new.element_id);
  return null;
end $$;
create trigger requesting_unit_added after insert on ext_demand
    for each row when (new.requesting_unit_id is not null) execute function requesting_unit_changed();
create trigger requesting_unit_changed after update of requesting_unit_id on ext_demand
    for each row when (old.requesting_unit_id is distinct from new.requesting_unit_id) execute function requesting_unit_changed();

create function confidentiality_changes_shares() returns trigger
    language plpgsql
    as $$
begin
  update elements set shared_read = element_share_units(id, false) where id = new.id;
  return null;
end $$;
create trigger confidentiality_changes_shares after update of confidential_root_id on elements
    for each row when ((old.confidential_root_id is null) <> (new.confidential_root_id is null)) execute function confidentiality_changes_shares();

-- Le richieste che ci sono già, con ciò che contengono.
with recursive sub(id) as (
  select d.element_id from ext_demand d where d.requesting_unit_id is not null
  union
  select e.id from elements e join sub on e.parent_id = sub.id
) update elements e set shared_read = element_share_units(e.id, false) from sub where e.id = sub.id;

-- 3. Gli avvisi arrivano a chi apre l'elemento, da qualunque parte gli venga la lettura: prima contavano solo i ruoli
--    sull'organizzazione, e chi legge attraverso il proprio reparto o ha il lavoro in carico non riceveva niente.
create function element_notice_reader(p_element uuid, p_member uuid) returns boolean
    language sql stable
    as $$
  select exists (select from elements e where e.id = p_element
    and program_notice_allowed(e.id, p_member)
    and (conf_can_see(e.confidential_root_id, p_member) or conf_shared_ok(e.shared_read, p_member))
    and case element_space_read(e.id, p_member) when 1 then true when 0 then
      org_holds(p_member, 'element.read')
      or e.reporter_id = p_member or e.assignee_id = p_member
      or element_assigned(e.id, p_member)
      or e.id = any (signer_elements(p_member))
      or e.unit_id = any (perimeter_units(p_member, 'element.read'))
      or e.shared_read && unit_reach(perimeter_units(p_member, 'element.read'))
      or (member_internal(p_member) and exists (select from org_units u where u.id = e.unit_id and u.visibility = 'open'))
      else false end)
$$;
