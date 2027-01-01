-- Le parti che una variazione chiede di togliere: restano nel piano finché chi firma non dice sì. Le variazioni già aperte
-- non ne hanno: le loro parti sono uscite quando sono state tolte.
alter table ext_change_request add column removals uuid[] not null default '{}';

-- Chi deve firmare legge ciò che firma, anche fuori dal suo perimetro o dal solo portale. L'approvazione di una variazione
-- sta sul progetto, o sul budget se chiede altri soldi: la variazione e le voci che cambia si aggiungono qui, altrimenti chi
-- decide ne vede soltanto la sigla. Il ruolo si cerca fra chi lo ricopre solo se la persona lo ha da qualche parte, perché la
-- funzione gira a ogni elenco.
create or replace function signer_elements(p_member uuid) returns uuid[]
    language sql stable
    as $$
  with named as (
    select st.request_id, rq.element_id
    from approval_steps st
    join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
    where st.decision = 'pending' and rq.status = 'pending' and rq.element_id is not null
      and (st.approver_member_id = p_member
        or exists (select from approval_step_members sm where sm.tenant_id = st.tenant_id and sm.step_id = st.id and sm.member_id = p_member))
  ), signed as (
    select x.element_id, x.deviations
    from ext_change_request x
    where x.status = 'pending' and x.approval_request_id is not null
      and (x.approval_request_id in (select request_id from named)
        or exists (select from approval_steps st
          join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
          join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
          where st.tenant_id = x.tenant_id and st.request_id = x.approval_request_id and st.decision = 'pending' and rq.status = 'pending'
            and exists (select from role_assignments ra where ra.tenant_id = r.tenant_id and ra.role_id = r.id
              and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member))
            and p_member in (select h.member_id from signer_holders(rq.element_id, r.id, coalesce(st.approver_level, 'element'), st.approver_level_unit_id) h)))
  )
  select coalesce(array_agg(distinct id), '{}') from (
    select element_id as id from named
    union all
    select element_id from signed
    union all
    select (d->>'id')::uuid from signed, jsonb_array_elements(signed.deviations) d
  ) elements_to_sign
$$;
