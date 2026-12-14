-- Lo storico rimane in ext_impact. Il piano considera solo le decisioni operative.
alter table ext_impact drop constraint ext_impact_change_kind_check;
alter table ext_impact add check (change_kind in ('new','change','config','decommission','none','verify','pending'));

create view scope_impacts with (security_invoker = true) as
 select x.* from ext_impact x
 join elements e on e.tenant_id=x.tenant_id and e.id=x.element_id
 left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
 where e.deleted_at is null and coalesce(o.category,'') <> 'cancelled'
   and x.change_kind <> 'none';
create view delivery_impacts with (security_invoker = true) as
 select * from scope_impacts where change_kind in ('new','change','config','decommission');
grant select on scope_impacts, delivery_impacts to mytrack_app;

create or replace function impact_priority(p uuid) returns integer language sql stable as $$
 select (select count(*)::integer from delivery_impacts y where y.tenant_id=x.tenant_id
  and y.request_id=x.request_id and y.priority_order<=x.priority_order)
 from delivery_impacts x where x.element_id=p and x.priority_order is not null
$$;
