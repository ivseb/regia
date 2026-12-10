-- Gli avvisi «Aspetta la tua decisione…» di richieste già chiuse prima della 0367 restavano da leggere: diventano
-- letti, come fa da ora in poi il trigger approval_close_notifications. Stesse condizioni; niente si cancella.
update notifications n set read_at = now()
from approval_requests r
where n.kind = 'approval' and n.read_at is null
  and coalesce(n.payload->>'event', '') in ('', 'reminder', 'overdue', 'escalation')
  and r.tenant_id = n.tenant_id and r.id::text = n.payload->>'request_id' and r.status <> 'pending';
