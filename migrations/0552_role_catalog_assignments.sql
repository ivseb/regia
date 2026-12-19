-- Un solo catalogo di ruoli e una sola tabella di incarichi.
--
-- I ruoli sugli elementi entrano nel catalogo dei ruoli: un ruolo dichiara i permessi (che valgono
-- quando l'incarico è sull'organizzazione o su un'unità), le capacità (che valgono sull'elemento) e
-- dove si può assegnare. Un incarico è titolare (persona, gruppo o unità) + ruolo + ambito
-- (organizzazione, spazio, unità con o senza sotto-unità, elemento) + date + origine + motivo.

alter table roles
  add column capabilities jsonb not null default '{}'::jsonb,
  add column scopes text[] not null default '{org,unit}',
  add constraint roles_scopes_check check (scopes <> '{}' and scopes <@ array['org', 'unit', 'object']);

alter table role_assignments drop constraint ra_holder;
alter table role_assignments
  add column holder_unit_id uuid,
  add column element_id uuid,
  add column unit_id uuid,
  add column include_sub boolean not null default true,
  add column valid_from timestamptz not null default now(),
  add column origin text not null default 'manual' check (origin in ('manual', 'idp', 'manager', 'system')),
  add column reason text check (reason is null or length(reason) <= 500),
  add column granted_by uuid,
  add constraint ra_holder check (num_nonnulls(member_id, group_id, holder_unit_id) = 1),
  add constraint ra_scope check (num_nonnulls(space_id, element_id, unit_id) <= 1),
  add foreign key (tenant_id, holder_unit_id) references org_units(tenant_id, id) on delete cascade,
  add foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade,
  add foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete cascade,
  add foreign key (tenant_id, granted_by) references members(tenant_id, id) on delete set null (granted_by);
create index on role_assignments(tenant_id, element_id) where element_id is not null;
create index on role_assignments(tenant_id, unit_id) where unit_id is not null;
create index on role_assignments(tenant_id, holder_unit_id) where holder_unit_id is not null;
create index on role_assignments(tenant_id, granted_by) where granted_by is not null;
create unique index role_assignments_object_uq on role_assignments
  (tenant_id, element_id, role_id, coalesce(member_id, group_id, holder_unit_id)) where element_id is not null;

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    -- Stessa chiave: un ruolo solo, con i permessi del catalogo e le capacità sull'elemento.
    update roles r set capabilities = s.capabilities, scopes = '{org,unit,object}'
      from stakeholder_roles s where s.tenant_id = t and r.tenant_id = t and r.key = s.key;
    insert into roles (tenant_id, id, key, name, capabilities, scopes)
      select s.tenant_id, s.id, s.key,
             case when exists (select from roles x where x.tenant_id = t and lower(x.name) = lower(s.name))
                    or exists (select from stakeholder_roles y where y.tenant_id = t and lower(y.name) = lower(s.name) and y.key < s.key)
                  then s.name || ' (' || s.key || ')' else s.name end,
             s.capabilities, '{object}'
      from stakeholder_roles s
      where s.tenant_id = t and not exists (select from roles r where r.tenant_id = t and r.key = s.key);
    update project_roles p set role_id = r.id
      from stakeholder_roles s join roles r on r.tenant_id = s.tenant_id and r.key = s.key
      where p.tenant_id = t and s.tenant_id = t and p.role_id = s.id and r.id <> s.id;
    insert into role_assignments (tenant_id, role_id, member_id, group_id, holder_unit_id, element_id, created_at, valid_from)
      select sh.tenant_id, r.id, sh.member_id, sh.group_id, sh.org_unit_id, sh.element_id, sh.created_at, sh.created_at
      from stakeholders sh
      join stakeholder_roles s on s.tenant_id = sh.tenant_id and s.id = sh.role_id
      join roles r on r.tenant_id = s.tenant_id and r.key = s.key
      where sh.tenant_id = t
      on conflict do nothing;
  end loop;
end $$;

alter table project_roles drop constraint project_roles_tenant_id_role_id_fkey,
  add foreign key (tenant_id, role_id) references roles(tenant_id, id) on delete cascade;
drop table stakeholders;
drop table stakeholder_roles;
drop function stakeholders_refresh_approvals();

-- Nel catalogo unico il nome è unico: un ruolo di partenza (con chiave) il cui nome è già preso
-- da un altro ruolo prende la chiave tra parentesi, invece di non essere creato.
create function roles_free_name() returns trigger language plpgsql as $$
begin
  if new.key is not null and exists (select from roles r where r.tenant_id = new.tenant_id
       and lower(r.name) = lower(new.name) and r.key is distinct from new.key) then
    new.name := new.name || ' (' || new.key || ')';
  end if;
  return new;
end $$;
create trigger roles_free_name before insert on roles for each row execute function roles_free_name();

-- Unità di cui una persona fa parte o che guida: valgono come titolare di un incarico.
create function member_unit_ids(p_member uuid) returns setof uuid language sql stable as $$
  select um.unit_id from unit_members um
  where um.member_id = p_member and (um.valid_to is null or um.valid_to >= current_date)
  union
  select u.id from org_units u where u.manager_id = p_member and not u.archived
$$;

-- La persona tiene l'incarico: direttamente, tramite un gruppo o tramite un'unità.
create function assignment_held(p_member uuid, p_group uuid, p_unit uuid, p_person uuid)
returns boolean language sql stable as $$
  select p_member = p_person
    or (p_group is not null and p_group in (select member_groups(p_person)))
    or (p_unit is not null and p_unit in (select member_unit_ids(p_person)))
$$;

create function assignment_active(p_from timestamptz, p_to timestamptz) returns boolean language sql stable as $$
  select p_from <= now() and (p_to is null or p_to > now())
$$;

-- Un fornitore non riceve ruoli sull'organizzazione, sugli spazi o sulle unità; su un elemento sì.
create or replace function supplier_no_roles() returns trigger language plpgsql as $$
begin
  if new.member_id is not null and new.element_id is null and exists (
       select 1 from members m where m.tenant_id = new.tenant_id and m.id = new.member_id and m.member_type = 'supplier') then
    raise exception 'un membro fornitore non riceve ruoli né gruppi' using errcode = 'P0001', hint = 'supplier.no_roles';
  end if;
  return new;
end $$;

create or replace function members_supplier_type() returns trigger language plpgsql as $$
begin
  if new.member_type = 'supplier' and old.member_type is distinct from 'supplier' then
    delete from role_assignments where tenant_id = new.tenant_id and member_id = new.id and element_id is null;
    delete from group_members where tenant_id = new.tenant_id and member_id = new.id;
  end if;
  if old.member_type = 'supplier' and new.member_type is distinct from 'supplier' then
    delete from supplier_members where tenant_id = new.tenant_id and member_id = new.id;
  end if;
  return new;
end $$;

-- Un incarico su un elemento cambia chi deve firmare le approvazioni in corso.
create function role_assignments_refresh_approvals() returns trigger language plpgsql as $$
declare
  rec record;
  el uuid;
  ten uuid;
begin
  if tg_op = 'DELETE' then
    el := old.element_id; ten := old.tenant_id;
  else
    el := coalesce(new.element_id, old.element_id); ten := new.tenant_id;
  end if;
  if el is null then
    return null;
  end if;
  for rec in select id from approval_requests where tenant_id = ten and element_id = el and status = 'pending' loop
    perform approval_refresh_assignees(rec.id, ten);
  end loop;
  return null;
end $$;
create trigger role_assignments_approvals after insert or delete or update on role_assignments
  for each row execute function role_assignments_refresh_approvals();

create or replace function approval_refresh_assignees(p_request uuid, p_tenant uuid default null) returns void
language plpgsql as $$
declare
  t uuid := coalesce(p_tenant, app_tenant());
  st text;
  active smallint;
begin
  if t is null then
    raise exception 'approval_refresh_assignees: tenant mancante';
  end if;
  select status into st from approval_requests where tenant_id = t and id = p_request;
  if st is null then
    return;
  end if;
  delete from approval_step_assignees a
  using approval_steps s
  where a.tenant_id = t and s.tenant_id = t and s.request_id = p_request and a.step_id = s.id;
  if st <> 'pending' then
    return;
  end if;
  select min(ordinal) into active from approval_steps where tenant_id = t and request_id = p_request and decision = 'pending';
  if active is null then
    return;
  end if;
  insert into approval_step_assignees (tenant_id, step_id, member_id, body_id)
    select s.tenant_id, s.id, s.approver_member_id, s.approver_body_id
    from approval_steps s
    where s.tenant_id = t and s.request_id = p_request and s.ordinal = active and s.decision = 'pending'
      and (s.approver_member_id is not null or s.approver_body_id is not null);
  -- Chi ha il ruolo sull'elemento: persona, gruppo, o le persone dell'unità titolare.
  insert into approval_step_assignees (tenant_id, step_id, member_id, group_id)
    select distinct s.tenant_id, s.id, coalesce(ra.member_id, um.member_id), ra.group_id
    from approval_steps s
    join approval_requests rq on rq.tenant_id = s.tenant_id and rq.id = s.request_id
    join roles r on r.tenant_id = s.tenant_id and r.key = s.approver_role_key
    join role_assignments ra on ra.tenant_id = s.tenant_id and ra.element_id = rq.element_id and ra.role_id = r.id
      and assignment_active(ra.valid_from, ra.expires_at)
    left join unit_members um on um.tenant_id = ra.tenant_id and um.unit_id = ra.holder_unit_id
      and (um.valid_to is null or um.valid_to >= current_date)
    where s.tenant_id = t and s.request_id = p_request and s.ordinal = active and s.decision = 'pending'
      and (ra.member_id is not null or ra.group_id is not null or um.member_id is not null)
      and not exists (select 1 from approval_step_signatures g where g.tenant_id = s.tenant_id and g.step_id = s.id
        and (g.member_id = coalesce(ra.member_id, um.member_id) or g.member_id in (select group_effective_members(ra.group_id))));
  insert into approval_step_assignees (tenant_id, step_id, group_id)
    select s.tenant_id, s.id, s.approver_group_id
    from approval_steps s
    where s.tenant_id = t and s.request_id = p_request and s.ordinal = active and s.decision = 'pending' and s.approver_group_id is not null;
  insert into approval_step_assignees (tenant_id, step_id, member_id)
    select s.tenant_id, s.id, pm.member_id
    from approval_steps s
    join approval_step_members pm on pm.tenant_id = s.tenant_id and pm.step_id = s.id
    where s.tenant_id = t and s.request_id = p_request and s.ordinal = active and s.decision = 'pending' and s.approver_pool;
end $$;

-- Ruoli sull'organizzazione con poteri di amministrazione o di revisione: vedono anche il riservato.
create function org_privileged(p_member uuid) returns boolean language sql stable as $$
  select exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
    where ra.space_id is null and ra.element_id is null and ra.unit_id is null
      and assignment_active(ra.valid_from, ra.expires_at)
      and ro.permissions && array['*', 'tenant.admin', 'audit.read']
      and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member))
$$;

-- Chi ha un incarico sull'elemento.
create function element_assigned(p_element uuid, p_member uuid) returns boolean language sql stable as $$
  select exists (select 1 from role_assignments ra where ra.element_id = p_element
    and assignment_active(ra.valid_from, ra.expires_at)
    and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member))
$$;

create or replace function conf_can_see(p_root uuid, p_member uuid) returns boolean
language sql stable cost 200 as $$
  select p_root is null or p_member is null
    or exists (select 1 from elements r where r.id = p_root
               and (r.reporter_id = p_member or r.created_by = p_member))
    or element_assigned(p_root, p_member)
    or exists (select 1 from element_visibility ev where ev.element_id = p_root
               and (ev.member_id = p_member or ev.group_id in (select member_groups(p_member))))
    or org_privileged(p_member)
$$;

create or replace function element_involved(p_element uuid, p_member uuid) returns boolean
language sql stable cost 200 as $$
  select p_member is not null and (
    exists (select 1 from elements e where e.id = p_element
            and (e.reporter_id = p_member or e.created_by = p_member or e.assignee_id = p_member))
    or element_assigned(p_element, p_member)
    or exists (select 1 from notifications n where n.element_id = p_element and n.member_id = p_member)
    or exists (select 1 from approval_requests ar
               join approval_steps st on st.tenant_id = ar.tenant_id and st.request_id = ar.id
               where ar.element_id = p_element
                 and (st.approver_member_id = p_member
                      or exists (select 1 from governance_body_members bm
                                 where bm.tenant_id = st.tenant_id and bm.body_id = st.approver_body_id and bm.member_id = p_member)
                      or exists (select 1 from approval_step_assignees sa
                                 where sa.tenant_id = st.tenant_id and sa.step_id = st.id
                                   and (sa.member_id = p_member
                                        or sa.group_id in (select member_groups(p_member))
                                        or exists (select 1 from governance_body_members bm
                                                   where bm.tenant_id = sa.tenant_id and bm.body_id = sa.body_id and bm.member_id = p_member)))))
    or exists (select 1 from elements k
               join element_types kt on kt.tenant_id = k.tenant_id and kt.id = k.type_id and kt.key = 'risk'
               join relations rel on rel.tenant_id = k.tenant_id and k.id in (rel.source_id, rel.target_id)
               join elements pj on pj.tenant_id = k.tenant_id and pj.deleted_at is null
                    and (pj.id = case when rel.source_id = k.id then rel.target_id else rel.source_id end
                         or pj.id in (select pr.project_id from project_requests pr
                                      where pr.tenant_id = k.tenant_id
                                        and pr.request_id = case when rel.source_id = k.id then rel.target_id else rel.source_id end))
               join element_types pt on pt.tenant_id = pj.tenant_id and pt.id = pj.type_id and pt.key = 'project'
               join role_assignments ra on ra.tenant_id = pj.tenant_id and ra.element_id = pj.id
                    and assignment_active(ra.valid_from, ra.expires_at)
               join roles sr on sr.tenant_id = ra.tenant_id and sr.id = ra.role_id and sr.key = 'project_manager'
               where k.id = p_element
                 and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member))
  )
$$;

create or replace function managed_elements(p_member uuid) returns setof uuid language sql stable as $$
  select e.id from elements e where e.assignee_id = p_member and e.deleted_at is null
  union
  select ra.element_id from role_assignments ra
  join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  where ra.element_id is not null and r.key in ('project_manager', 'sponsor')
    and assignment_active(ra.valid_from, ra.expires_at)
    and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member) $$;

create or replace function space_access(p_space uuid, p_member uuid) returns text[] language sql stable as $$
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
    where ra.space_id is null and ra.element_id is null and ra.unit_id is null and '*' = any(r.permissions)
      and assignment_active(ra.valid_from, ra.expires_at)
      and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member)
  ) x
$$;

create or replace function area_privileged(person uuid) returns boolean language sql stable as $$
  select org_privileged(person)
$$;

create or replace function area_can_read(root uuid,item uuid,person uuid) returns boolean language sql stable as $$
 select person is null or area_privileged(person)
 or exists(select from area_publications p join work_areas a on a.id=p.area_id
    where p.element_id=root and not a.archived and (a.expires_on is null or a.expires_on>=current_date)
      and (a.mode='open' or a.id in (select area_id from area_duties(person))
        or exists(select from area_participants x join area_duties(person) d on x.area_id=d.area_id where x.element_id=root)))
 or element_assigned(root, person) or element_assigned(item, person)
$$;

create or replace function area_allows_edit(item uuid,person uuid) returns boolean language sql stable as $$
 select exists(select from elements e where e.id=item and (e.area_root_id is null or area_privileged(person)
 or e.assignee_id=person or e.reporter_id=person or element_assigned(e.id, person)
 or (e.area_root_id is not null and element_assigned(e.area_root_id, person))
 or exists(select from area_publications p join area_duties(person) d on (d.area_id=p.area_id or exists(
 select from area_participants x where x.element_id=p.element_id and x.area_id=d.area_id))
 where p.element_id=e.area_root_id and d.duty in ('coordinate','delivery'))))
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
            or ra.group_id in (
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
