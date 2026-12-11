-- Un trasferimento di stanziamento tra due aree non riguarda nessuna richiesta: prima la sua approvazione si agganciava
-- al primo portafoglio o alla prima richiesta dell'organizzazione, che finché si decideva risultava «In approvazione» e
-- non si poteva modificare. Ora sta da sola, come le settimane di timesheet, e porta il proprio titolo («Da → A»).
alter table approval_requests add column title text not null default '';

alter table approval_requests drop constraint approval_requests_subject_element;
alter table approval_requests add constraint approval_requests_subject_element check (
  case when subject = 'timesheet'
       then element_id is null and timesheet_member_id is not null and timesheet_week is not null
       when subject = 'budget_transfer'
       then element_id is not null or title <> ''
       else element_id is not null end);

-- I trasferimenti già chiesti: si staccano dall'elemento estraneo. Resta agganciato solo chi sposta soldi da o verso
-- quell'elemento (un nodo del budget che è una richiesta o un progetto).
update approval_requests rq set element_id = null, title = x.title
from (
  select t.tenant_id, t.approval_request_id as id, fa.element_id as from_el, ta.element_id as to_el,
         coalesce(fu.name, nullif(fa.name, ''), '?') || ' → ' || coalesce(tu.name, nullif(ta.name, ''), '?') as title
  from allocation_transfers t
  join budget_allocations fa on fa.tenant_id = t.tenant_id and fa.id = t.from_allocation_id
  join budget_allocations ta on ta.tenant_id = t.tenant_id and ta.id = t.to_allocation_id
  left join org_units fu on fu.tenant_id = fa.tenant_id and fu.id = fa.org_unit_id
  left join org_units tu on tu.tenant_id = ta.tenant_id and tu.id = ta.org_unit_id
  where t.approval_request_id is not null
) x
where rq.tenant_id = x.tenant_id and rq.id = x.id and rq.subject = 'budget_transfer'
  and x.from_el is null and x.to_el is null;
