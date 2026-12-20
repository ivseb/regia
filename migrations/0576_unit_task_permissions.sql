-- I compiti d'unità valgono su ogni unità, non solo sui programmi: Lettura legge il lavoro dell'unità,
-- Business e Collaudo lo leggono e lo commentano, Sviluppo lo modifica e ne ordina il backlog, Coordinamento lo legge per
-- ordinarlo. Si aggiornano solo i compiti che l'organizzazione non ha cambiato (ancora senza permessi);
-- al Coordinamento si aggiunge la lettura in ogni caso.

update roles set permissions = array['element.read']
 where key = 'unit_read' and permissions = '{}';

update roles set permissions = array['element.read', 'comment.write']
 where key in ('unit_business', 'unit_test') and permissions = '{}';

update roles set permissions = array['element.read', 'element.write', 'backlog.rank', 'comment.write']
 where key = 'unit_delivery' and permissions = '{}';

update roles set permissions = array['element.read'] || permissions
 where key = 'unit_coordinate' and not permissions @> array['element.read'];

-- Su un programma il lavoro di questi compiti lo decide program_duties e il lavoro sta nei team delle
-- applicazioni, non sotto il programma: i permessi sugli elementi varrebbero su un'unità vuota e
-- chiuderebbero la persona in un perimetro senza niente dentro. Lì restano solo gli altri permessi.
create or replace function unit_grants(p_person uuid) returns table(unit_id uuid, include_sub boolean, permissions text[])
    language sql stable
    as $$
  select ra.unit_id, ra.include_sub,
    case when u.kind = 'program' and r.key in ('unit_read', 'unit_delivery', 'unit_business', 'unit_test', 'unit_coordinate')
      then array(select p from unnest(r.permissions) p where p not in ('element.read', 'element.write', 'comment.write'))
      else r.permissions end
  from role_assignments ra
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
