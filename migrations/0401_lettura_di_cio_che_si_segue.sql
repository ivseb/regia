-- Lettura per modulo, seconda parte: chi segue un progetto legge i rischi che lo riguardano.
--
-- Il project manager apre la scheda dei rischi collegati ai progetti di cui è project manager, di persona o per
-- gruppo, anche se collegati da altri, e di quelli collegati alle richieste di quei progetti (la Panoramica del
-- progetto li mostra insieme). È una lettura: modificare e togliere restano di chi gestisce i rischi. Chi smette
-- di essere project manager smette di leggere, perché la regola si valuta a ogni lettura.
--
-- La regola sta in element_involved, che è l'unico punto da cui passano scheda, registro, ricerca ed esportazioni.
create or replace function element_involved(p_element uuid, p_member uuid) returns boolean
language sql stable cost 200 as $$
  select p_member is not null and (
    exists (select 1 from elements e where e.id = p_element
            and (e.reporter_id = p_member or e.created_by = p_member or e.assignee_id = p_member))
    or exists (select 1 from stakeholders sh where sh.element_id = p_element
               and (sh.member_id = p_member or sh.group_id in (select member_groups(p_member))))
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
               join stakeholders sh on sh.tenant_id = pj.tenant_id and sh.element_id = pj.id
               join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'project_manager'
               where k.id = p_element
                 and (sh.member_id = p_member or sh.group_id in (select member_groups(p_member))))
  )
$$;
