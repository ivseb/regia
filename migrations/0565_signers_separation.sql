-- Chi firma un passo che chiede un ruolo: si cerca prima sull'oggetto, poi sull'unità responsabile e
-- risalendo l'albero, infine sull'organizzazione. Il livello trovato si fotografa all'apertura del
-- passo. In più: ruoli incompatibili fra loro (separazione statica) e organi con membri sospesi.

alter table approval_steps
  add column approver_level text check (approver_level in ('element', 'unit', 'unit_sub', 'org')),
  add column approver_level_unit_id uuid,
  add foreign key (tenant_id, approver_level_unit_id) references org_units (tenant_id, id)
    on delete set null (approver_level_unit_id);
create index on approval_steps (tenant_id, approver_level_unit_id) where approver_level_unit_id is not null;

-- Gli incarichi con il ruolo al livello indicato: «element» sull'oggetto; «unit» sull'unità indicata
-- (qualunque incarico); «unit_sub» sull'unità indicata, che è antenata di quella responsabile, quindi
-- solo gli incarichi che comprendono le sotto-unità; «org» su tutta l'organizzazione.
create function signer_assignments(p_element uuid, p_role uuid, p_level text, p_unit uuid)
returns setof role_assignments language sql stable as $$
  select ra.* from role_assignments ra
  where ra.role_id = p_role and assignment_active(ra.valid_from, ra.expires_at)
    and case p_level
      when 'element' then ra.element_id = p_element
      when 'unit' then ra.element_id is null and ra.unit_id = p_unit
      when 'unit_sub' then ra.element_id is null and ra.unit_id = p_unit and ra.include_sub
      when 'org' then ra.element_id is null and ra.space_id is null and ra.unit_id is null
      else false end
$$;

-- Le persone attive che hanno il ruolo a quel livello: titolari diretti, membri dei gruppi titolari e
-- delle unità titolari. Sopra l'oggetto un fornitore non firma (tetto del tipo di accesso).
create function signer_holders(p_element uuid, p_role uuid, p_level text, p_unit uuid)
returns table (member_id uuid) language sql stable as $$
  with a as (select * from signer_assignments(p_element, p_role, p_level, p_unit)),
  h(member_id) as (
    select a.member_id from a where a.member_id is not null
    union
    select gm from a, group_effective_members(a.group_id) gm where a.group_id is not null
    union
    select um.member_id from a join unit_members um on um.tenant_id = a.tenant_id and um.unit_id = a.holder_unit_id
      and (um.valid_to is null or um.valid_to >= current_date)
  )
  select m.id from h join members m on m.id = h.member_id and m.status = 'active'
    and (p_level = 'element' or m.member_type <> 'supplier')
$$;

-- Il livello più vicino con almeno una persona attiva: l'oggetto, l'unità responsabile, i suoi
-- antenati dal più vicino, l'organizzazione. Nessuna riga: nessuno ha il ruolo.
create function role_signer_level(p_element uuid, p_role_key text)
returns table (level text, unit_id uuid) language sql stable as $$
  with recursive up(id, depth) as (
    select e.unit_id, 0 from elements e where e.id = p_element and e.unit_id is not null
    union all
    select u.parent_id, up.depth + 1 from up join org_units u on u.id = up.id
    where u.parent_id is not null and up.depth < 50
  ), role as (select id from roles where key = p_role_key),
  cand(ord, level, unit_id) as (
    select -1, 'element', null::uuid
    union all select up.depth, case when up.depth = 0 then 'unit' else 'unit_sub' end, up.id from up
    union all select 1000000, 'org', null::uuid
  )
  select c.level, c.unit_id from cand c, role
  where exists (select from signer_holders(p_element, role.id, c.level, c.unit_id))
  order by c.ord limit 1
$$;

-- Un incarico cambia chi deve firmare le approvazioni in corso: sull'oggetto quelle dell'oggetto; su
-- un'unità o sull'organizzazione i passi con quel ruolo il cui livello fotografato è quello.
create function refresh_approvals_for_assignment(p_tenant uuid, p_element uuid, p_unit uuid, p_role uuid)
returns void language plpgsql as $$
declare
  rec record;
begin
  if p_element is not null then
    for rec in select id from approval_requests where tenant_id = p_tenant and element_id = p_element and status = 'pending' loop
      perform approval_refresh_assignees(rec.id, p_tenant);
    end loop;
    return;
  end if;
  for rec in select distinct q.id from approval_requests q
      join approval_steps s on s.tenant_id = q.tenant_id and s.request_id = q.id and s.decision = 'pending'
      join roles ro on ro.tenant_id = s.tenant_id and ro.key = s.approver_role_key and ro.id = p_role
      where q.tenant_id = p_tenant and q.status = 'pending'
        and ((p_unit is null and s.approver_level = 'org')
          or (p_unit is not null and s.approver_level in ('unit', 'unit_sub') and s.approver_level_unit_id = p_unit)) loop
    perform approval_refresh_assignees(rec.id, p_tenant);
  end loop;
end $$;

create or replace function role_assignments_refresh_approvals() returns trigger language plpgsql as $$
begin
  if tg_op <> 'INSERT' then
    perform refresh_approvals_for_assignment(old.tenant_id, old.element_id, old.unit_id, old.role_id);
  end if;
  if tg_op <> 'DELETE' then
    perform refresh_approvals_for_assignment(new.tenant_id, new.element_id, new.unit_id, new.role_id);
  end if;
  return null;
end $$;

-- Chi ha il ruolo, al livello fotografato dal passo, è tra chi deve decidere.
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
  insert into approval_step_assignees (tenant_id, step_id, member_id, group_id)
    select distinct s.tenant_id, s.id, coalesce(ra.member_id, um.member_id), ra.group_id
    from approval_steps s
    join approval_requests rq on rq.tenant_id = s.tenant_id and rq.id = s.request_id
    join roles r on r.tenant_id = s.tenant_id and r.key = s.approver_role_key
    cross join lateral signer_assignments(rq.element_id, r.id, coalesce(s.approver_level, 'element'), s.approver_level_unit_id) ra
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

-- Ruoli incompatibili sulla stessa persona (coppie non ordinate, memorizzate con role_a < role_b) e
-- come si comporta l'organizzazione: avviso (di partenza) o blocco.
create table role_incompatibilities (
  tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
  role_a uuid not null,
  role_b uuid not null,
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, role_a, role_b),
  check (role_a < role_b),
  foreign key (tenant_id, role_a) references roles(tenant_id, id) on delete cascade,
  foreign key (tenant_id, role_b) references roles(tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members(tenant_id, id) on delete set null (created_by)
);
create index on role_incompatibilities (tenant_id, role_b);
create index on role_incompatibilities (tenant_id, created_by) where created_by is not null;
select enable_tenant_rls('role_incompatibilities');

create table separation_settings (
  tenant_id uuid primary key default app_tenant() references tenants(id) on delete cascade,
  mode text not null default 'warn' check (mode in ('warn', 'block')),
  updated_by uuid,
  updated_at timestamptz not null default now(),
  foreign key (tenant_id, updated_by) references members(tenant_id, id) on delete set null (updated_by)
);
create index on separation_settings (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('separation_settings');

-- L'unità è quella indicata o sta sotto di essa.
create function org_unit_is_under(p_child uuid, p_ancestor uuid) returns boolean language sql stable as $$
  with recursive up(id, depth) as (
    select p_child, 0
    union all
    select u.parent_id, up.depth + 1 from up join org_units u on u.id = up.id where u.parent_id is not null and up.depth < 50
  ) select exists (select from up where id = p_ancestor)
$$;

-- Due ambiti di incarico si sovrappongono se sono la stessa unità, se uno comprende le sotto-unità e
-- contiene l'altro, se è lo stesso oggetto, o se uno dei due è l'intera organizzazione (unità e
-- oggetto nulli). Un oggetto conta come la sua unità responsabile, senza sotto-unità.
create function assignment_scopes_overlap(ua uuid, sa boolean, ea uuid, ub uuid, sb boolean, eb uuid)
returns boolean language sql stable as $$
  select case
    when ua is null and ea is null then true
    when ub is null and eb is null then true
    when ea is not null and eb is not null then ea = eb
    else coalesce((
      select x.u = y.u or (x.s and org_unit_is_under(y.u, x.u)) or (y.s and org_unit_is_under(x.u, y.u))
      from (select coalesce(ua, (select unit_id from elements where id = ea)) as u, ea is null and sa as s) x,
           (select coalesce(ub, (select unit_id from elements where id = eb)) as u, eb is null and sb as s) y
      where x.u is not null and y.u is not null), false)
  end
$$;

-- Un organo conta solo i membri attivi: chi è sospeso non vota e non fa numero per il quorum.
create or replace function body_effective_members(p_body uuid) returns table (member_id uuid, voting boolean, via_group uuid)
language sql stable as $$
  select x.member_id, bool_or(x.voting), (array_agg(x.via_group order by x.ord))[1]
  from (
    select bm.member_id, bm.voting, null::uuid as via_group, 0 as ord
    from governance_body_members bm where bm.body_id = p_body
    union all
    select m.member_id, bg.voting, bg.group_id, 1
    from governance_body_groups bg, lateral group_effective_members(bg.group_id) m(member_id)
    where bg.body_id = p_body
  ) x join members mb on mb.id = x.member_id and mb.status = 'active'
  group by x.member_id
$$;

-- Quando una sospensione lascia l'organo con meno votanti del quorum, avvisa presidente e segretario.
create function members_suspension_quorum() returns trigger language plpgsql as $$
begin
  insert into notifications (tenant_id, member_id, kind, payload)
  select b.tenant_id, r.member_id, 'meeting',
    jsonb_build_object('event', 'quorum_at_risk', 'body_id', b.id, 'body', b.name, 'voting', v.n,
      'required', coalesce(b.quorum, v.n / 2 + 1), 'member', new.display_name)
  from governance_bodies b
  cross join lateral (select count(*) as n from body_effective_members(b.id) e where e.voting) v
  cross join lateral (select b.chair_id union select b.secretary_id) r(member_id)
  join members rm on rm.tenant_id = b.tenant_id and rm.id = r.member_id and rm.status = 'active'
  left join notification_prefs p on p.member_id = rm.id
  where b.tenant_id = new.tenant_id and not b.archived and r.member_id is not null
    and v.n < coalesce(b.quorum, v.n / 2 + 1)
    and not ('meeting' = any (coalesce(p.muted_kinds, '{}')))
    and (exists (select from governance_body_members bm where bm.body_id = b.id and bm.member_id = new.id)
      or exists (select from governance_body_groups bg join group_members gm on gm.group_id = bg.group_id
                 where bg.body_id = b.id and gm.member_id = new.id));
  return null;
end $$;
create trigger members_suspension_quorum after update of status on members
  for each row when (new.status = 'suspended' and old.status is distinct from 'suspended')
  execute function members_suspension_quorum();
