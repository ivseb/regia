-- NULL identifica i passi normali, anche per tutte le richieste già aperte.
-- La fotografia all'invio si aggiunge alle evidenze ancora presenti alla firma.
alter table approval_steps add column review_exclusions uuid[];

-- Chi è personalmente assegnato al lavoro della fase o vi ha registrato ore.
-- Le attività di piano seguono il WP. Gli epic possono essere figli del WP
-- o dell'impatto da cui nasce. UNION interrompe anche eventuali cicli.
create function phase_contributors(p_phase uuid) returns setof uuid
language sql stable strict as $$
  with recursive wp as (
    select w.element_id, w.impact_id
    from ext_work_package w join elements e on e.tenant_id=w.tenant_id and e.id=w.element_id
    where w.tenant_id=app_tenant() and w.phase_id=p_phase and e.deleted_at is null
  ), agile(id) as (
    select e.id from elements e
    join element_types t on t.tenant_id=e.tenant_id and t.id=e.type_id and t.key='epic'
    where e.tenant_id=app_tenant() and e.deleted_at is null
      and e.parent_id in (select element_id from wp union select impact_id from wp)
    union
    select c.id from elements c join agile a on a.id=c.parent_id
    where c.tenant_id=app_tenant() and c.deleted_at is null
  ), items(id) as (
    select element_id from wp
    union select a.element_id from ext_plan_activity a
      where a.tenant_id=app_tenant() and a.work_package_id in (select element_id from wp)
    union select id from agile
  ), work as (
    select e.id,e.assignee_id from elements e join items i on e.id=i.id
    where e.tenant_id=app_tenant() and e.deleted_at is null
  )
  select assignee_id from work where assignee_id is not null
  union select l.member_id from work_logs l join work w on w.id=l.element_id
    where l.tenant_id=app_tenant()
$$;
