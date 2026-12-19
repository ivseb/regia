-- I responsabili della configurazione diventano incarichi. Non c'è più una tabella a parte: «responsabile di
-- un'area» è un incarico sull'organizzazione con il ruolo «Gestore <area>»; «responsabile di un oggetto» (un
-- processo, un modello di valutazione, un catalogo dei requisiti, una politica d'approvazione, una voce del
-- portale, un organo) è un incarico del ruolo «Gestore di un …» con l'oggetto indicato in config_kind e config_key.
-- Titolare, date, origine, motivo, revoca e storia sono quelli di ogni altro incarico.

alter table roles
  add column config_area text check (config_area is null or config_area in ('processes', 'reviews', 'requirements',
    'devsecops', 'approvals', 'portal', 'governance', 'organization', 'compliance', 'risks', 'continuity', 'documents'));
alter table roles drop constraint roles_scopes_check,
  add constraint roles_scopes_check check (scopes <> '{}' and scopes <@ array['org', 'unit', 'object', 'config']);
-- Per ogni area un ruolo d'area e al più uno d'oggetto.
create unique index roles_config_area_uq on roles (tenant_id, config_area, (scopes @> array['config'])) where config_area is not null;

alter table role_assignments
  add column config_kind text check (config_kind is null or config_kind in ('process', 'review_template', 'review_type',
    'requirements_catalog', 'approval_policy', 'portal_entry', 'governance_body')),
  add column config_key text check (config_key is null or length(config_key) between 1 and 200),
  add constraint ra_config_object check ((config_kind is null) = (config_key is null)
    and (config_kind is null or num_nonnulls(space_id, element_id, unit_id) = 0));
create index role_assignments_config_idx on role_assignments (tenant_id, config_kind, config_key) where config_kind is not null;
create unique index role_assignments_config_uq on role_assignments
  (tenant_id, role_id, config_kind, config_key, coalesce(member_id, group_id, holder_unit_id))
  where config_kind is not null and revoked_at is null;

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    -- Ruoli d'area (sull'organizzazione, con il permesso di modulo dove l'area ne ha uno) e d'oggetto (senza permessi).
    insert into roles (tenant_id, key, name, permissions, scopes, config_area)
    select t, v.k, case when exists (select from tenant_language where tenant_id = t and locale = 'en') then v.en else v.it end,
      v.perms, '{org}', v.area
    from (values
      ('config_processes', 'Gestore processi', 'Process manager', '{}'::text[], 'processes'),
      ('config_reviews', 'Gestore valutazioni', 'Assessment manager', '{}', 'reviews'),
      ('config_requirements', 'Gestore requisiti', 'Requirements manager', '{requirements.admin}', 'requirements'),
      ('config_devsecops', 'Gestore DevSecOps', 'DevSecOps manager', '{devsecops.admin}', 'devsecops'),
      ('config_approvals', 'Gestore approvazioni', 'Approvals manager', '{}', 'approvals'),
      ('config_portal', 'Gestore portale', 'Portal manager', '{}', 'portal'),
      ('config_governance', 'Gestore organi di governance', 'Governance bodies manager', '{}', 'governance'),
      ('config_organization', 'Gestore organizzazione', 'Organization manager', '{}', 'organization'),
      ('config_compliance', 'Gestore conformità', 'Compliance manager', '{grc.admin}', 'compliance'),
      ('config_risks', 'Gestore rischi', 'Risk manager', '{risk.admin}', 'risks'),
      ('config_continuity', 'Gestore continuità', 'Continuity manager', '{continuity.admin}', 'continuity'),
      ('config_documents', 'Gestore documenti', 'Documents manager', '{}', 'documents')) v(k, it, en, perms, area)
    on conflict do nothing;
    insert into roles (tenant_id, key, name, permissions, scopes, config_area)
    select t, v.k, case when exists (select from tenant_language where tenant_id = t and locale = 'en') then v.en else v.it end,
      '{}', '{config}', v.area
    from (values
      ('config_object_processes', 'Gestore di un processo', 'Manager of one process', 'processes'),
      ('config_object_reviews', 'Gestore di un modello o tipo di valutazione', 'Manager of one assessment template or type', 'reviews'),
      ('config_object_requirements', 'Gestore di un catalogo dei requisiti', 'Manager of one requirements catalog', 'requirements'),
      ('config_object_approvals', 'Gestore di un iter di approvazione', 'Manager of one approval workflow', 'approvals'),
      ('config_object_portal', 'Gestore di una voce del portale', 'Manager of one portal entry', 'portal'),
      ('config_object_governance', 'Gestore di un organo di governance', 'Manager of one governance body', 'governance')) v(k, it, en, area)
    on conflict do nothing;

    -- Gli incarichi di prima passano con lo stesso id (la guida di configurazione li richiama per id). Un
    -- fornitore non tiene ruoli sull'organizzazione: se ne trovasse uno, il suo incarico non si porta dietro.
    insert into role_assignments (tenant_id, id, role_id, member_id, group_id, config_kind, config_key,
      valid_from, origin, reason, granted_by, created_at)
    select o.tenant_id, o.id, r.id, o.member_id, o.group_id, nullif(o.kind, ''), nullif(o.key, ''),
      o.created_at, 'manual', coalesce(nullif(btrim(o.note), ''), 'Responsabile della configurazione'), o.created_by, o.created_at
    from config_owners o
    join roles r on r.tenant_id = o.tenant_id and r.config_area = o.area and (r.scopes @> array['config']) = (o.kind <> '')
    left join members m on m.tenant_id = o.tenant_id and m.id = o.member_id
    where o.tenant_id = t and coalesce(m.member_type, '') <> 'supplier';
  end loop;
end $$;

-- La guida di configurazione richiama l'incarico per id: ora è un incarico.
delete from setup_assignments s where not exists (select from role_assignments ra where ra.tenant_id = s.tenant_id and ra.id = s.owner_id);
alter table setup_assignments drop constraint setup_assignments_tenant_id_owner_id_fkey;
drop table config_owners;
alter table setup_assignments add constraint setup_assignments_owner_fk
  foreign key (tenant_id, owner_id) references role_assignments(tenant_id, id) on delete cascade;

-- Gli incarichi di configurazione in corso, con l'area presa dal ruolo: chi guarda «chi gestisce» legge qui.
-- area, kind e key sono quelli di prima (kind e key vuoti per l'area intera).
create view config_assignments with (security_invoker = true) as
select ra.tenant_id, ra.id, r.config_area as area, coalesce(ra.config_kind, '') as kind, coalesce(ra.config_key, '') as key,
  ra.member_id, ra.group_id, ra.holder_unit_id, ra.reason as note, ra.granted_by as created_by, ra.created_at
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where r.config_area is not null and ra.revoked_at is null and assignment_active(ra.valid_from, ra.expires_at)
  and ra.space_id is null and ra.element_id is null and ra.unit_id is null
  and (ra.config_key is not null) = (r.scopes @> array['config']);

-- La persona gestisce l'area (p_kind e p_key vuoti) o l'oggetto: per sé, tramite un gruppo o tramite un'unità.
create function config_holds(p_person uuid, p_area text, p_kind text, p_key text) returns boolean
language sql stable as $$
  select exists (select from config_assignments c
    where c.area = p_area and (c.kind = '' or (c.kind = p_kind and c.key = p_key))
      and assignment_held(c.member_id, c.group_id, c.holder_unit_id, p_person))
$$;
