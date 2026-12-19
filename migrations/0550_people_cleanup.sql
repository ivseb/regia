-- Un ruolo o un'appartenenza a un gruppo scaduti smettono di valere alla richiesta
-- successiva, non quando passa il job che li rimuove.
create or replace function member_groups(p_member uuid) returns setof uuid
language sql stable as $$
  with recursive on_(v) as (select group_inheritance_on()),
  g(id) as (
    select gm.group_id from group_members gm
    where gm.member_id = p_member and (gm.expires_at is null or gm.expires_at > now())
    union
    select p.parent_id from groups p join g on p.id = g.id
    where p.parent_id is not null and (select v from on_)
  ) select id from g
$$;

create or replace function group_effective_members(p_group uuid) returns setof uuid
language sql stable as $$
  with recursive on_(v) as (select group_inheritance_on()),
  g(id) as (
    select p_group
    union
    select c.id from groups c join g on c.parent_id = g.id where (select v from on_)
  ) select distinct gm.member_id from group_members gm join g on g.id = gm.group_id
    where gm.expires_at is null or gm.expires_at > now()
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
        where ra.tenant_id = m.tenant_id and ra.space_id is null
          and (ra.expires_at is null or ra.expires_at > now())
          and r.permissions && array['*', 'tenant.admin']
          and (ra.member_id = m.id or ra.group_id in (
            with recursive g(id) as (
              select gm.group_id from group_members gm
              where gm.tenant_id = m.tenant_id and gm.member_id = m.id
                and (gm.expires_at is null or gm.expires_at > now())
              union
              select p.parent_id from groups p join g on p.tenant_id = m.tenant_id and p.id = g.id
              where p.parent_id is not null and ts.group_inheritance
            ) select id from g)))))
  )
$$;

-- Colonne mai lette.
alter table stakeholder_roles drop column permissions, drop column raci;
alter table spaces drop column default_visibility_group_id;

-- «Ospite» non aveva una logica propria; «auditor» ripeteva il ruolo Auditor, che resta
-- l'unico modo di essere revisore.
do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    insert into role_assignments (tenant_id, role_id, member_id)
      select t, r.id, m.id from members m join roles r on r.tenant_id = m.tenant_id and r.key = 'auditor'
      where m.tenant_id = t and m.member_type = 'auditor'
        and not exists (select from role_assignments x where x.member_id = m.id and x.role_id = r.id and x.space_id is null);
    update members set member_type = 'standard' where tenant_id = t and member_type in ('guest', 'auditor');
  end loop;
end $$;

alter table members drop constraint members_member_type_check,
  add constraint members_member_type_check check (member_type in ('standard', 'requester', 'service', 'supplier'));
