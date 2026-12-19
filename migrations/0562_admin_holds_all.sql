-- Chi amministra l'organizzazione (tenant.admin) passa ogni controllo, come chi ha "*": lo dice anche il
-- calcolo dei permessi al login (internal/platform/auth). Gli spazi riservati e la ricerca di chi ha un
-- permesso lo riconoscono allo stesso modo.
create or replace function space_access(p_space uuid, p_member uuid) returns text[]
language sql stable as $$
  select coalesce(array_agg(distinct p), '{}') from (
    select unnest(r.permissions) as p
    from role_assignments ra
    join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
    where ra.space_id = p_space and assignment_active(ra.valid_from, ra.expires_at)
      and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member)
    union all
    select '*'
    from role_assignments ra
    join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
    where ra.space_id is null and ra.element_id is null and ra.unit_id is null
      and r.permissions && array['*', 'tenant.admin']
      and assignment_active(ra.valid_from, ra.expires_at)
      and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member)
  ) x
$$;

create or replace function org_holds(p_person uuid, p_perm text) returns boolean
language sql stable as $$
  select exists (select from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
    where ra.space_id is null and ra.element_id is null and ra.unit_id is null
      and assignment_active(ra.valid_from, ra.expires_at)
      and (r.permissions && array[p_perm, '*', 'tenant.admin'])
      and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person)
        or (ra.member_id in (select substituted_members(p_person))
          and not r.permissions && array['*', 'tenant.admin', 'access.review', 'access.import'])))
$$;

-- L'MFA per chi amministra guarda gli stessi incarichi del calcolo dei permessi: d'organizzazione (non su
-- spazi, elementi o unità), attivi, tenuti di persona, per gruppo o per unità.
create or replace function account_mfa_required(p_account uuid) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select exists (
    select 1
    from members m
    join tenants t on t.id = m.tenant_id and t.status = 'active'
    where m.account_id = p_account and m.status = 'active' and m.member_type = 'supplier'
  ) or exists (
    select 1
    from members m
    join tenants t on t.id = m.tenant_id and t.status = 'active'
    join tenant_security ts on ts.tenant_id = m.tenant_id
    where m.account_id = p_account and m.status = 'active'
      and (ts.mfa_policy = 'all' or (ts.mfa_policy = 'admins' and exists (
        select 1 from role_assignments ra
        join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
        where ra.tenant_id = m.tenant_id and ra.space_id is null and ra.element_id is null and ra.unit_id is null
          and assignment_active(ra.valid_from, ra.expires_at)
          and r.permissions && array['*', 'tenant.admin']
          and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))))
  )
$$;
