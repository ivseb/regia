-- Chi è designato in un passo di firma ancora aperto vede l'oggetto da firmare, come chi l'ha aperto o
-- chi ci lavora: è un incarico implicito che cessa con il passo.
create function signer_elements(p_member uuid) returns uuid[]
language sql stable as $$
  select coalesce(array_agg(distinct rq.element_id), '{}')
  from approval_steps st
  join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
  where st.decision = 'pending' and rq.status = 'pending' and rq.element_id is not null
    and (st.approver_member_id = p_member
      or exists (select from approval_step_members sm where sm.tenant_id = st.tenant_id and sm.step_id = st.id and sm.member_id = p_member))
$$;

drop policy unit_perimeter on elements;
create policy unit_perimeter on elements as restrictive for select using (
  (select perimeter_read_all())
  or unit_id = any ((select perimeter_units(conf_viewer(), 'element.read'))::uuid[])
  or shared_read && (select unit_reach(perimeter_units(conf_viewer(), 'element.read')))
  or (unit_id in (select id from org_units where visibility = 'open') and (select member_internal(conf_viewer())))
  or reporter_id = conf_viewer() or assignee_id = conf_viewer()
  or element_assigned(id, conf_viewer())
  or id = any ((select signer_elements(conf_viewer()))::uuid[])
  or (space_id is not null and 'element.read' = any (space_access(space_id, conf_viewer())))
);
