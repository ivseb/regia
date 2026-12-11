-- Lettura per modulo (rbac/letture.go, engine/lettura_tipo.go).
--
-- Rischi, incidenti, fornitori ICT con i contratti e vulnerabilità non si leggono più con il solo
-- element.read: hanno un permesso di lettura proprio (risk.read, incident.read, provider.read,
-- vuln.read). Chi è coinvolto in un singolo elemento lo legge comunque.

-- Chi è coinvolto in un elemento: chi lo ha creato o segnalato, a chi è assegnato, i suoi stakeholder
-- (di persona o per gruppo), chi lo deve o lo ha dovuto approvare (di persona, per gruppo o come
-- membro dell'organo) e chi ne ha ricevuto un avviso.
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
  )
$$;

-- I ruoli predefiniti ricevono le letture secondo la tabella approvata. Chi gestisce un modulo lo
-- legge già per implicazione (risk.admin, incident.manage, devsecops.vuln, devsecops.admin, audit.read):
-- qui si scrivono lo stesso, così la pagina dei ruoli le mostra.
create temporary table _letture (key text, perms text[]) on commit drop;
insert into _letture values
  ('risk_manager',       array['risk.read','incident.read','provider.read','vuln.read']),
  ('incident_manager',   array['risk.read','incident.read','provider.read','vuln.read']),
  ('compliance_officer', array['risk.read','incident.read','provider.read','vuln.read']),
  ('auditor',            array['risk.read','incident.read','provider.read','vuln.read']),
  ('security_ops',       array['risk.read','incident.read','vuln.read']),
  ('devsecops_admin',    array['incident.read','vuln.read']),
  ('release_manager',    array['incident.read','vuln.read']),
  ('dpo',                array['risk.read','incident.read','provider.read']),
  ('continuity_manager', array['risk.read','incident.read','provider.read']),
  ('architect',          array['incident.read','provider.read','vuln.read']),
  ('portfolio_manager',  array['risk.read']),
  ('finance',            array['provider.read']),
  ('editor',             array['incident.read','vuln.read']);

update roles r set permissions = (
    select array_agg(p order by ord) from (
      select p, min(ord) as ord from unnest(r.permissions || l.perms) with ordinality as u(p, ord) group by p) x)
  from _letture l
  where r.key = l.key and not r.permissions @> l.perms and not r.permissions @> array['*'];

-- I ruoli che un'organizzazione si è creata (senza chiave) e che oggi leggono gli elementi tengono le
-- quattro letture: non si toglie nulla a un ruolo che non conosciamo. L'amministratore trova l'elenco
-- nella pagina dei ruoli (role_notices) e decide lui che cosa stringere.
create table role_notices (
  tenant_id uuid not null,
  role_id uuid not null,
  kind text not null,
  created_at timestamptz not null default now(),
  seen_at timestamptz,
  seen_by uuid,
  primary key (tenant_id, role_id, kind),
  foreign key (tenant_id, role_id) references roles (tenant_id, id) on delete cascade,
  foreign key (tenant_id, seen_by) references members (tenant_id, id) on delete set null (seen_by)
);
select enable_tenant_rls('role_notices');

insert into role_notices (tenant_id, role_id, kind)
  select r.tenant_id, r.id, 'module_reads_kept' from roles r
  where r.key is null and r.permissions @> array['element.read']
    and not r.permissions @> array['risk.read','incident.read','provider.read','vuln.read']
    and not r.permissions @> array['*'];

update roles r set permissions = (
    select array_agg(p order by ord) from (
      select p, min(ord) as ord
      from unnest(r.permissions || array['risk.read','incident.read','provider.read','vuln.read']) with ordinality as u(p, ord)
      group by p) x)
  where r.key is null and r.permissions @> array['element.read']
    and not r.permissions @> array['risk.read','incident.read','provider.read','vuln.read']
    and not r.permissions @> array['*'];
