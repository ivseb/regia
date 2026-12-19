-- Gruppi piatti: un gruppo è un elenco di persone, da IdP o manuale, senza padri né eredità.
-- Sostituzione: chi sostituisce per «tutto» riceve per il periodo gli incarichi diretti del
-- titolare, sugli elementi e sull'organizzazione, mai i poteri d'amministratore.

create or replace function member_groups(p_member uuid) returns setof uuid language sql stable as $$
  select gm.group_id from group_members gm
  where gm.member_id = p_member and (gm.expires_at is null or gm.expires_at > now())
$$;

create or replace function group_effective_members(p_group uuid) returns setof uuid language sql stable as $$
  select distinct gm.member_id from group_members gm
  where gm.group_id = p_group and (gm.expires_at is null or gm.expires_at > now())
$$;

-- Titolari che la persona sostituisce adesso per tutti gli incarichi (un solo livello).
create function substituted_members(p_person uuid) returns setof uuid language sql stable as $$
  select d.from_member_id from delegations d
  where d.to_member_id = p_person and d.scope = 'all' and now() >= d.valid_from and now() < d.valid_to
$$;

-- Il sostituto ha gli incarichi del titolare sugli elementi (firme, coinvolgimento, riservatezza).
create or replace function element_assigned(p_element uuid, p_member uuid) returns boolean language sql stable as $$
  select exists (select 1 from role_assignments ra where ra.element_id = p_element
    and assignment_active(ra.valid_from, ra.expires_at)
    and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member)
      or ra.member_id in (select substituted_members(p_member))))
$$;

create or replace function account_mfa_required(p_account uuid) returns boolean
language sql stable security definer set search_path to 'public', 'pg_temp' as $$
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
        where ra.tenant_id = m.tenant_id and ra.space_id is null and ra.element_id is null
          and ra.valid_from <= now() and (ra.expires_at is null or ra.expires_at > now())
          and r.permissions && array['*', 'tenant.admin']
          and (ra.member_id = m.id
            or ra.holder_unit_id in (select um.unit_id from unit_members um where um.tenant_id = m.tenant_id and um.member_id = m.id)
            or ra.group_id in (select gm.group_id from group_members gm
              where gm.tenant_id = m.tenant_id and gm.member_id = m.id
                and (gm.expires_at is null or gm.expires_at > now()))))))
  )
$$;

drop function group_inheritance_on();
alter table tenant_security drop column group_inheritance;
alter table groups drop column parent_id;
