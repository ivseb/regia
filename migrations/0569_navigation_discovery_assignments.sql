-- Due concetti a parte spariscono dal modello persone/ruoli.
--
-- 1. Il menu per gruppo: il menu mostra ciò che i permessi e gli incarichi della persona permettono,
--    non un elenco di moduli scelto per gruppo.
-- 2. I membri della Discovery: l'accesso di lettura, redazione e pubblicazione diventa un incarico
--    sulla Discovery, con titolare (persona, gruppo o unità), date, motivo e revoca come gli altri.

drop table group_navigation;

-- Una Discovery non è un elemento: l'incarico ha un ambito suo. Il ruolo che vale su una Discovery dichiara
-- l'ambito «discovery» e non porta permessi, perché gli incarichi senza altro ambito valgono per l'organizzazione.
alter table roles drop constraint roles_scopes_check,
  add constraint roles_scopes_check check (scopes <> '{}' and scopes <@ array['org', 'unit', 'object', 'config', 'discovery']),
  add constraint roles_discovery_only check (not ('discovery' = any(scopes)) or (scopes = '{discovery}' and permissions = '{}'));

alter table role_assignments drop constraint ra_scope,
  add column discovery_id uuid,
  add constraint ra_scope check (num_nonnulls(space_id, element_id, unit_id, discovery_id) <= 1
    and (config_kind is null or discovery_id is null)),
  add foreign key (tenant_id, discovery_id) references discoveries(tenant_id, id) on delete cascade;
create index on role_assignments(tenant_id, discovery_id) where discovery_id is not null;
create unique index role_assignments_discovery_uq on role_assignments
  (tenant_id, discovery_id, role_id, coalesce(member_id, group_id, holder_unit_id))
  where discovery_id is not null and revoked_at is null;

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    insert into roles (tenant_id, key, name, permissions, scopes, delegable)
    select t, k.key,
           case when exists (select from tenant_language where tenant_id = t and locale = 'en') then k.name_en else k.name_it end,
           '{}', '{discovery}', false
    from (values
      ('discovery_reader', 'Lettore della Discovery', 'Discovery reader'),
      ('discovery_editor', 'Redattore della Discovery', 'Discovery editor'),
      ('discovery_publisher', 'Chi pubblica dalla Discovery', 'Discovery publisher')
    ) as k(key, name_it, name_en)
    on conflict do nothing;

    insert into role_assignments (tenant_id, role_id, member_id, discovery_id, origin, valid_from, created_at)
    select m.tenant_id, r.id, m.member_id, m.discovery_id, 'manual', now(), now()
    from discovery_members m
    join roles r on r.tenant_id = m.tenant_id
      and r.key = case m.access when 'publish' then 'discovery_publisher' when 'edit' then 'discovery_editor' else 'discovery_reader' end
    where m.tenant_id = t
    on conflict do nothing;
  end loop;
end $$;

-- Il livello più alto fra gli incarichi validi oggi che la persona tiene sulla Discovery, per sé, tramite
-- un gruppo o tramite un'unità; vuoto se non ne ha.
create function discovery_access_of(p_discovery uuid, p_member uuid) returns text language sql stable as $$
  select coalesce((
    select case max(case r.key when 'discovery_publisher' then 3 when 'discovery_editor' then 2 else 1 end)
             when 3 then 'publish' when 2 then 'edit' when 1 then 'read' end
    from role_assignments ra
    join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and 'discovery' = any(r.scopes)
    where ra.discovery_id = p_discovery and ra.revoked_at is null
      and assignment_active(ra.valid_from, ra.expires_at)
      and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_member)), '')
$$;

create or replace function discovery_visible(d uuid) returns boolean language sql stable as $$
 select exists (select from discoveries where id=d and owner_id=app_member())
 or discovery_access_of(d, app_member()) <> ''
 or exists (select from discovery_overrides where discovery_id=d and member_id=app_member()
  and session_hash=current_setting('regia.discovery_override',true) and expires>now())
$$;

drop table discovery_members;
