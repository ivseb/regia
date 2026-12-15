-- La ripianificazione cambia solo due_at. Il riferimento usato all'apertura resta
-- leggibile anche dopo una modifica della matrice SLA o una riapertura del caso.
alter table vuln_campaigns
  add column initial_due_at timestamptz,
  add column reference_at timestamptz,
  add column reference_due_at timestamptz,
  add column reference_rule text check (reference_rule in ('sla', 'sample48', 'planning'));

-- Per lo storico recuperiamo solo ciò che è attestato nell'evento di apertura.
-- Senza tale evento la data iniziale resta sconosciuta.
update vuln_campaigns c
set initial_due_at = (a.payload->>'due_at')::timestamptz
from audit_log a
where a.tenant_id = c.tenant_id and a.entity_id = c.id
  and a.entity_type = 'vuln_campaign' and a.action = 'devsecops.campaign_open'
  and a.payload->>'due_at' is not null;
