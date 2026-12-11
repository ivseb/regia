-- Modulo del portale: chi ha pubblicato la versione online (K26). updated_by dice l'ultima modifica qualunque, anche
-- una bozza salvata dopo. Dove il registro ricorda l'ultima pubblicazione della voce si recupera da lì.
alter table portal_entries add column published_by uuid;
alter table portal_entries add constraint portal_entries_published_by_fk
  foreign key (tenant_id, published_by) references members (tenant_id, id) on delete set null (published_by);
create index on portal_entries (tenant_id, published_by);
update portal_entries p set published_by = x.actor_member_id
from (select distinct on (a.tenant_id, a.payload->>'entry') a.tenant_id, a.payload->>'entry' as key, a.actor_member_id
      from audit_log a where a.action = 'portal.entry.publish' and a.actor_member_id is not null
      order by a.tenant_id, a.payload->>'entry', a.at desc, a.seq desc) x
where x.tenant_id = p.tenant_id and x.key = p.key
  and exists (select 1 from members m where m.tenant_id = p.tenant_id and m.id = x.actor_member_id);
