-- Dopo la 0371, per i trasferimenti tra due aree già chiesti quando si agganciavano a una richiesta estranea.

-- Gli avvisi ancora da leggere aprivano quella richiesta, dove il trasferimento non c'è più: ora dicono quale
-- trasferimento è e aprono il budget per area. Quelli già letti restano come sono.
update notifications n set element_id = null, payload = n.payload || jsonb_build_object('title', rq.title)
from approval_requests rq
where rq.tenant_id = n.tenant_id and rq.id::text = n.payload->>'request_id'
  and rq.subject = 'budget_transfer' and rq.element_id is null and rq.title <> ''
  and n.kind = 'approval' and n.read_at is null and n.element_id is not null;

-- Uno approvato con condizioni torna alla richiesta di prima, letta dalla storia: le condizioni si vedono e si chiudono
-- dalla scheda di un elemento, e senza non si troverebbero più. È già deciso, quindi non blocca niente.
update approval_requests rq set element_id = e.id
from activities a, elements e
where a.tenant_id = rq.tenant_id and a.kind = 'approval' and a.field_key = 'requested' and a.added->>'request_id' = rq.id::text
  and e.tenant_id = a.tenant_id and e.id = a.element_id
  and rq.subject = 'budget_transfer' and rq.element_id is null and rq.status <> 'pending'
  and exists (select 1 from approval_conditions c where c.tenant_id = rq.tenant_id and c.request_id = rq.id);
