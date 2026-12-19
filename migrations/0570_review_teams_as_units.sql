-- Il team che valuta è un'unità dell'albero: il responsabile è quello dell'unità, chi valuta
-- sono i suoi membri. Gli SLA e l'escalation passano al tipo di valutazione.
-- Le unità create qui sono di tipo «department»: un team di consegna (kind «team») compare negli elenchi
-- del lavoro e della capacità, e chi valutava non ne faceva parte.

alter table review_types
  add column sla_days integer not null default 5 check (sla_days between 1 and 250),
  add column reminder_days integer not null default 1 check (reminder_days between 0 and 60),
  add column escalation_days integer check (escalation_days between 1 and 120);

create temporary table review_team_unit (
  tenant_id uuid not null, team_id uuid not null, unit_id uuid not null, primary key (tenant_id, team_id)
);

do $$
declare
  t uuid;
  r record;
  u uuid;
  root uuid;
  code_free boolean;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    -- Radice: l'unica unità senza padre, se è una sola; altrimenti i team nuovi restano senza padre.
    select case when count(*) = 1 then min(id::text)::uuid end into root
      from org_units where tenant_id = t and parent_id is null and not archived;
    for r in select * from review_teams where tenant_id = t order by created_at, id loop
      select id into u from org_units
        where tenant_id = t and kind in ('team', 'department') and lower(name) = lower(r.name)
        order by (kind = 'team') desc, archived, created_at limit 1;
      select not exists (select 1 from org_units where tenant_id = t and code = r.key) into code_free;
      if u is null then
        u := gen_random_uuid();
        insert into org_units (tenant_id, id, name, parent_id, kind, code, manager_id, archived)
          values (t, u, r.name, root, 'department', case when code_free then r.key else r.key || '_review' end, r.lead_id, r.archived);
      else
        -- Un'unità già presente tiene il suo responsabile; se non ne ha uno prende quello del team.
        update org_units set manager_id = coalesce(manager_id, r.lead_id),
            code = coalesce(code, case when code_free then r.key end)
          where tenant_id = t and id = u;
      end if;
      insert into review_team_unit values (t, r.id, u);
      insert into unit_members (tenant_id, unit_id, member_id)
        select t, u, g.member_id from group_effective_members(r.group_id) g(member_id)
        join members m on m.tenant_id = t and m.id = g.member_id and m.member_type <> 'supplier'
        on conflict do nothing;
    end loop;
  end loop;
end $$;

-- Il ruolo «team valutatore» sulle valutazioni già aperte passa dal gruppo all'unità.
update role_assignments ra set group_id = null, holder_unit_id = x.unit_id
  from ext_review e
  join review_teams rt on rt.tenant_id = e.tenant_id and rt.id = e.team_id
  join review_team_unit x on x.tenant_id = rt.tenant_id and x.team_id = rt.id
  join roles ro on ro.tenant_id = e.tenant_id and ro.key = 'reviewer'
  where ra.tenant_id = e.tenant_id and ra.element_id = e.element_id and ra.role_id = ro.id
    and ra.group_id = rt.group_id;

update review_types y set sla_days = rt.sla_days, reminder_days = rt.reminder_days, escalation_days = rt.escalation_days
  from review_teams rt where rt.tenant_id = y.tenant_id and rt.id = y.team_id;

alter table review_types drop constraint review_types_tenant_id_team_id_fkey;
alter table ext_review drop constraint ext_review_tenant_id_team_id_fkey;
alter table ext_requirement drop constraint ext_requirement_tenant_id_verifier_team_id_fkey;

update review_types y set team_id = x.unit_id from review_team_unit x where x.tenant_id = y.tenant_id and x.team_id = y.team_id;
update ext_review e set team_id = x.unit_id from review_team_unit x where x.tenant_id = e.tenant_id and x.team_id = e.team_id;
update ext_requirement q set verifier_team_id = x.unit_id from review_team_unit x
  where x.tenant_id = q.tenant_id and x.team_id = q.verifier_team_id;

alter table review_types rename column team_id to unit_id;
alter table ext_review rename column team_id to unit_id;
alter table ext_requirement rename column verifier_team_id to verifier_unit_id;

alter table review_types add foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete restrict;
alter table ext_review add foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete restrict;
alter table ext_requirement add foreign key (tenant_id, verifier_unit_id) references org_units(tenant_id, id) on delete restrict;

alter index review_types_tenant_id_team_id_idx rename to review_types_tenant_id_unit_id_idx;
alter index ext_review_tenant_id_team_id_stage_idx rename to ext_review_tenant_id_unit_id_stage_idx;
alter index ext_review_team_queue_idx rename to ext_review_unit_queue_idx;
alter index ext_requirement_tenant_id_verifier_team_id_idx rename to ext_requirement_tenant_id_verifier_unit_id_idx;

drop table review_teams;
drop table review_team_unit;

-- Chi valuta per conto di un'unità: i suoi membri in corso di validità.
create function unit_has_member(p_unit uuid, p_member uuid) returns boolean language sql stable as $$
  select exists (select 1 from unit_members um where um.unit_id = p_unit and um.member_id = p_member
    and (um.valid_to is null or um.valid_to >= current_date))
$$;
