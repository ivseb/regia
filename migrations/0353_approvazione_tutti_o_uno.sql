-- K1 e K9 (valutazione di usabilità, 10/12/2026).
--
-- K1: ogni passo di approvazione ha la scelta «devono firmare tutti» / «ne basta uno». Prima un ruolo
-- tenuto da due persone si chiudeva con la prima firma: chi aggiungeva un approvatore toglieva un controllo.
-- Il passo della richiesta ricorda la modalità con cui si è aperto (le richieste già aperte restano
-- senza modalità e si chiudono come prima, con una firma); le firme intermedie di un passo «tutti» stanno
-- in approval_step_signatures finché non hanno firmato tutti.
--
-- K9: un gruppo può essere l'approvatore di un passo (approver_group_id, membri effettivi del gruppo).

alter table approval_steps add column mode text check (mode in ('all', 'any'));
alter table approval_steps add column approver_group_id uuid;
alter table approval_steps add foreign key (tenant_id, approver_group_id) references groups (tenant_id, id) on delete set null (approver_group_id);
alter table approval_steps drop constraint step_approver;
alter table approval_steps add constraint step_approver check (approver_pool or approver_group_id is not null or decision <> 'pending'
  or num_nonnulls(approver_member_id, approver_body_id, approver_role_key) >= 1);

create table approval_step_signatures (
  tenant_id uuid not null,
  step_id uuid not null,
  member_id uuid not null,
  decision text not null check (decision in ('approved', 'approved_with_conditions')),
  comment text,
  conditions text,
  signed_at timestamptz not null default now(),
  primary key (tenant_id, step_id, member_id),
  foreign key (tenant_id, step_id) references approval_steps (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade
);
select enable_tenant_rls('approval_step_signatures');

-- I passi già scritti in «Chi approva», di tutte le organizzazioni, passano a «devono firmare tutti».
update approval_policies p set rules = jsonb_set(p.rules, '{rules}', coalesce((
  select jsonb_agg(jsonb_set(r.v, '{steps}', coalesce((
      select jsonb_agg(case when s.v ? 'mode' then s.v else s.v || '{"mode": "all"}'::jsonb end order by s.o)
      from jsonb_array_elements(r.v -> 'steps') with ordinality s(v, o)), '[]'::jsonb)) order by r.o)
  from jsonb_array_elements(p.rules -> 'rules') with ordinality r(v, o)), '[]'::jsonb))
where jsonb_typeof(p.rules -> 'rules') = 'array'
  and exists (select 1 from jsonb_array_elements(p.rules -> 'rules') r(v)
              where jsonb_typeof(r.v -> 'steps') = 'array'
                and exists (select 1 from jsonb_array_elements(r.v -> 'steps') s(v) where not (s.v ? 'mode')));

-- Assegnatari del passo attivo: anche il gruppo scelto come approvatore, e chi ha già firmato un passo
-- «tutti» non risulta più tra chi deve decidere.
create or replace function approval_refresh_assignees(p_request uuid, p_tenant uuid default null) returns void language plpgsql as $$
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
    select s.tenant_id, s.id, sh.member_id, sh.group_id
    from approval_steps s
    join approval_requests rq on rq.tenant_id = s.tenant_id and rq.id = s.request_id
    join stakeholder_roles r on r.tenant_id = s.tenant_id and r.key = s.approver_role_key
    join stakeholders sh on sh.tenant_id = s.tenant_id and sh.element_id = rq.element_id and sh.role_id = r.id
    where s.tenant_id = t and s.request_id = p_request and s.ordinal = active and s.decision = 'pending'
      and (sh.member_id is not null or sh.group_id is not null)
      and not exists (select 1 from approval_step_signatures g where g.tenant_id = s.tenant_id and g.step_id = s.id
        and (g.member_id = sh.member_id or g.member_id in (select group_effective_members(sh.group_id))));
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
