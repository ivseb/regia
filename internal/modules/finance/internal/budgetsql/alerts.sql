-- name: AlertRecipients :many
-- Il responsabile attivo dell'unità che non ha ancora ricevuto l'avviso per quel nodo.
select m.id::text from members m
where m.status = 'active' and m.id = (select manager_id from org_units where id = sqlc.arg(org_unit_id)::uuid)
  and not exists (select 1 from notifications x where x.member_id = m.id and x.kind = 'budget'
                  and x.payload->>'event' = 'period_closing' and x.payload->>'node_id' = sqlc.arg(node_id)::text);

-- name: TenantsWithOpenPeriods :many
select distinct tenant_id::text from budget_periods where status in ('open','closing');
