-- La delega è valida solo sull'applicazione scelta e richiede anche un incarico
-- nell'area. Cambiare area, team o ruolo non estende la delega.
alter table area_applications add column planner_id uuid,
 add foreign key (tenant_id, planner_id) references members(tenant_id,id);
create index on area_applications(tenant_id,planner_id) where planner_id is not null;

-- Il livello avanza nello stesso commit degli avvisi. Una proroga riparte da zero.
alter table acceptance_conditions add column notice_level smallint not null default 0
 check (notice_level between 0 and 3);
create index on acceptance_conditions(tenant_id,due_on) where closed_at is null and notice_level<3;

-- Il canale delegato può riaprire solo i propri piani semplici. I piani creati
-- dal responsabile dei test rimangono nel percorso ordinario.
alter table acceptance_plans add column delegated boolean not null default false,
 add column warning_days int not null default 7 check(warning_days between 0 and 365);

-- Elenco, conteggio e posta usano la stessa verifica anche per gli avvisi
-- generici del portale. Un vecchio avviso privo di riferimento non è inoltrato.
create function area_delivery_allowed(person uuid, data jsonb)
returns boolean language sql stable as $$
 select case
 when data ? '_defect' then exists(
   select from shared_defects d join teams t on t.id=d.team_id
   join elements app on app.id=d.application_id and app.deleted_at is null and app.confidential_root_id is null
   where d.element_id=(data->>'_defect')::uuid and not d.hidden
   and ((t.lead_id=person and area_team_access(t.id,person))
    or ((d.reporter_id=person or exists(select from defect_checks c where c.element_id=d.element_id and c.member_id=person))
    and exists(select from area_duties(person) a join area_applications x on x.area_id=a.area_id
       where a.area_id=d.area_id and x.application_id=d.application_id and a.duty in ('coordinate','business','test')))))
 when data ? '_test' then exists(
   select from test_set_items i join test_sets s on i.test_set_id=s.id
   join acceptance_targets t on t.cycle_id=s.id join area_duties(person) a on a.area_id=t.area_id
   join elements e on e.id=i.test_case_id and e.deleted_at is null and conf_can_see(e.confidential_root_id,person)
   where i.test_set_id=(data->>'_test')::uuid and i.assignee_id=person and a.duty in ('coordinate','business','test')
   and s.status='open' and s.acceptance_status not in ('requested','signed') and i.status not in ('passed','na'))
 when data ? '_condition' then exists(
   select from acceptance_conditions c join test_sets s on s.id=c.cycle_id
   join elements e on e.id=s.application_element_id and e.deleted_at is null and conf_can_see(e.confidential_root_id,person)
   where c.id=(data->>'_condition')::uuid and c.closed_at is null and s.acceptance_status='signed'
   and (data->>'condition')=case c.notice_level when 1 then 'soon' when 2 then 'today' when 3 then 'late' end
   and (person in (c.owner_id,c.verifier_id) or (c.notice_level=3 and exists(
     select from acceptance_targets t join work_areas w on w.id=t.area_id
     join area_duties(person) a on a.area_id=w.id and a.duty='coordinate'
     where t.cycle_id=c.cycle_id and w.owner_id=person))))
 else false end
$$;
