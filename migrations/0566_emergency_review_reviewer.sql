-- Tre cose sugli incarichi: la revisione per responsabile (voci di tipo «incarico su unità o su oggetto»), l'accesso
-- d'emergenza (spento di default, marcato sul ruolo, con riesame obbligatorio) e il revisore esterno (ruolo di
-- sola lettura sull'organizzazione, assegnabile a una persona esterna, con scadenza obbligatoria).

-- Segni sul ruolo: può essere chiesto in emergenza; vale per una persona esterna sull'organizzazione; scadenza
-- obbligatoria entro tanti giorni.
alter table roles
  add column emergency boolean not null default false,
  add column external_org boolean not null default false,
  add column expiry_max_days integer check (expiry_max_days is null or expiry_max_days between 1 and 366);

alter table role_assignments drop constraint role_assignments_origin_check,
  add constraint role_assignments_origin_check check (origin in ('manual', 'idp', 'manager', 'system', 'idp_rule', 'emergency'));

alter table access_review_items drop constraint access_review_items_kind_check,
  add constraint access_review_items_kind_check
    check (kind in ('role', 'group', 'group_role', 'membership', 'app_role', 'unit_assignment'));

-- L'impostazione dell'organizzazione: l'accesso d'emergenza è spento finché chi amministra non lo accende.
create table tenant_emergency (
  tenant_id uuid primary key default app_tenant() references tenants(id) on delete cascade,
  enabled boolean not null default false,
  updated_at timestamptz not null default now(),
  updated_by uuid,
  foreign key (tenant_id, updated_by) references members(tenant_id, id) on delete set null (updated_by)
);
create index on tenant_emergency (tenant_id, updated_by) where updated_by is not null;
select enable_tenant_rls('tenant_emergency');

-- Ogni accesso d'emergenza: chi, dove, perché, per quanto tempo e come è andato il riesame.
create table emergency_accesses (
  tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  member_id uuid not null,
  role_id uuid not null,
  assignment_id uuid,
  unit_id uuid,
  element_id uuid,
  -- L'unità responsabile del bersaglio (l'unità stessa, o quella dell'oggetto): il suo responsabile riesamina.
  owner_unit_id uuid,
  target_label text not null default '',
  reason text not null check (length(reason) between 1 and 1000),
  starts_at timestamptz not null default now(),
  ends_at timestamptz not null,
  review_status text not null default 'open' check (review_status in ('open', 'closed')),
  review_outcome text check (review_outcome is null or review_outcome in ('justified', 'not_justified')),
  review_note text check (review_note is null or length(review_note) <= 2000),
  reviewed_by uuid,
  reviewed_at timestamptz,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  check (num_nonnulls(unit_id, element_id) = 1),
  check ((review_status = 'closed') = (review_outcome is not null)),
  foreign key (tenant_id, member_id) references members(tenant_id, id) on delete cascade,
  foreign key (tenant_id, role_id) references roles(tenant_id, id) on delete cascade,
  foreign key (tenant_id, assignment_id) references role_assignments(tenant_id, id) on delete set null (assignment_id),
  foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete cascade,
  foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade,
  foreign key (tenant_id, owner_unit_id) references org_units(tenant_id, id) on delete set null (owner_unit_id),
  foreign key (tenant_id, reviewed_by) references members(tenant_id, id) on delete set null (reviewed_by)
);
create index on emergency_accesses (tenant_id, member_id);
create index on emergency_accesses (tenant_id, role_id);
create index on emergency_accesses (tenant_id, assignment_id) where assignment_id is not null;
create index on emergency_accesses (tenant_id, unit_id) where unit_id is not null;
create index on emergency_accesses (tenant_id, element_id) where element_id is not null;
create index on emergency_accesses (tenant_id, owner_unit_id) where owner_unit_id is not null;
create index on emergency_accesses (tenant_id, reviewed_by) where reviewed_by is not null;
create index on emergency_accesses (tenant_id, review_status, ends_at);
select enable_tenant_rls('emergency_accesses');

-- Il revisore esterno in ogni organizzazione: sola lettura (i permessi «.read» del catalogo, senza il registro
-- di audit), solo sull'organizzazione, assegnabile a un esterno, scadenza obbligatoria entro 90 giorni.
do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    insert into roles (tenant_id, key, name, permissions, scopes, external_org, expiry_max_days)
    select t, 'external_reviewer',
      case when exists (select from tenant_language where tenant_id = t and locale = 'en') then 'External reviewer' else 'Revisore esterno' end,
      array['element.read', 'finance.read', 'grc.read', 'incident.read', 'privacy.read', 'provider.read', 'release.read', 'risk.read', 'vuln.read'],
      '{org}', true, 90
    on conflict do nothing;
  end loop;
end $$;

-- I responsabili di un'unità, dalla più vicina verso l'alto: chi la guida e poi chi guida i suoi antenati.
create function unit_manager_chain(p_unit uuid) returns uuid[] language sql stable as $$
  with recursive up(id, parent_id, manager_id, depth) as (
    select u.id, u.parent_id, u.manager_id, 0 from org_units u where u.id = p_unit
    union all
    select p.id, p.parent_id, p.manager_id, up.depth + 1 from org_units p join up on p.id = up.parent_id where up.depth < 64
  ) select coalesce(array_agg(manager_id order by depth) filter (where manager_id is not null), '{}') from up
$$;

-- Il tetto degli esterni resta: nessun ruolo a un fornitore, tranne un ruolo segnato «assegnabile a un esterno» dato
-- sull'organizzazione e con una scadenza (il revisore esterno).
create or replace function supplier_no_roles() returns trigger language plpgsql as $$
begin
  if new.member_id is not null and new.element_id is null and exists (
       select 1 from members m where m.tenant_id = new.tenant_id and m.id = new.member_id and m.member_type = 'supplier')
     and not (new.space_id is null and new.unit_id is null and new.expires_at is not null and exists (
       select 1 from roles r where r.tenant_id = new.tenant_id and r.id = new.role_id and r.external_org)) then
    raise exception 'un membro fornitore non riceve ruoli né gruppi' using errcode = 'P0001', hint = 'supplier.no_roles';
  end if;
  return new;
end $$;
