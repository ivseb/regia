-- Storia dell'albero e dell'unità responsabile, per rispondere a «chi poteva vedere questo oggetto in quella
-- data». Si tiene solo lo stato che è finito: una riga per ogni cambio, con la fine (valid_to); lo stato
-- in vigore è quello della riga di org_units o di elements. Lo stato in una data è la prima riga che finisce
-- dopo quella data, o la riga attuale se non ce n'è.
create table org_unit_history (
  tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  unit_id uuid not null,
  parent_id uuid,
  manager_id uuid,
  member_role_id uuid,
  visibility text,
  archived boolean not null,
  valid_to timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete cascade
);
create index on org_unit_history (tenant_id, unit_id, valid_to);
select enable_tenant_rls('org_unit_history');

create function org_unit_changed() returns trigger language plpgsql as $$
begin
  insert into org_unit_history (tenant_id, unit_id, parent_id, manager_id, member_role_id, visibility, archived)
  values (old.tenant_id, old.id, old.parent_id, old.manager_id, old.member_role_id, old.visibility, old.archived);
  return null;
end $$;
create trigger org_unit_changed after update of parent_id, manager_id, member_role_id, visibility, archived on org_units
  for each row when (old.parent_id is distinct from new.parent_id or old.manager_id is distinct from new.manager_id
    or old.member_role_id is distinct from new.member_role_id or old.visibility is distinct from new.visibility
    or old.archived is distinct from new.archived)
  execute function org_unit_changed();

-- L'albero com'era in un istante: le unità già create, con padre, responsabile, ruolo d'appartenenza,
-- visibilità e archiviazione di allora.
create function org_units_at(p_at timestamptz)
returns table (id uuid, parent_id uuid, manager_id uuid, member_role_id uuid, visibility text, archived boolean)
language sql stable as $$
  select u.id, coalesce(h.parent_id, case when h.id is null then u.parent_id end),
         case when h.id is null then u.manager_id else h.manager_id end,
         case when h.id is null then u.member_role_id else h.member_role_id end,
         coalesce(h.visibility, u.visibility), coalesce(h.archived, u.archived)
  from org_units u
  left join lateral (select x.* from org_unit_history x where x.unit_id = u.id and x.valid_to > p_at
                     order by x.valid_to limit 1) h on true
  where u.created_at <= p_at
$$;

create table element_unit_history (
  tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  element_id uuid not null,
  unit_id uuid,
  valid_to timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, element_id) references elements(tenant_id, id) on delete cascade
);
create index on element_unit_history (tenant_id, element_id, valid_to);
select enable_tenant_rls('element_unit_history');

create function element_unit_changed() returns trigger language plpgsql as $$
begin
  insert into element_unit_history (tenant_id, element_id, unit_id) values (old.tenant_id, old.id, old.unit_id);
  return null;
end $$;
create trigger element_unit_changed after update of unit_id on elements
  for each row when (old.unit_id is distinct from new.unit_id) execute function element_unit_changed();

-- Riorganizzazione preparata come bozza con data di efficacia: spostamenti di unità sotto un altro padre e
-- chiusure. Si programma dopo aver visto chi guadagna e chi perde accesso; il giro periodico la applica
-- nel giorno indicato, tutta insieme.
create table org_reorgs (
  tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  title text not null check (length(title) between 1 and 200),
  note text check (note is null or length(note) <= 2000),
  effective_on date not null,
  status text not null default 'draft' check (status in ('draft', 'scheduled', 'applied', 'cancelled')),
  created_by uuid,
  created_at timestamptz not null default now(),
  scheduled_by uuid,
  applied_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, created_by) references members(tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, scheduled_by) references members(tenant_id, id) on delete set null (scheduled_by)
);
create index on org_reorgs (tenant_id, status, effective_on);
create index on org_reorgs (tenant_id, created_by) where created_by is not null;
create index on org_reorgs (tenant_id, scheduled_by) where scheduled_by is not null;
select enable_tenant_rls('org_reorgs');

create table org_reorg_moves (
  tenant_id uuid not null default app_tenant() references tenants(id) on delete cascade,
  reorg_id uuid not null,
  unit_id uuid not null,
  -- new_parent_id nullo con close falso: l'unità va in cima all'albero.
  new_parent_id uuid,
  close boolean not null default false,
  primary key (tenant_id, reorg_id, unit_id),
  foreign key (tenant_id, reorg_id) references org_reorgs(tenant_id, id) on delete cascade,
  foreign key (tenant_id, unit_id) references org_units(tenant_id, id) on delete cascade,
  foreign key (tenant_id, new_parent_id) references org_units(tenant_id, id) on delete cascade
);
create index on org_reorg_moves (tenant_id, unit_id);
create index on org_reorg_moves (tenant_id, new_parent_id) where new_parent_id is not null;
select enable_tenant_rls('org_reorg_moves');

-- Le unità sopra un'unità in un istante, con la distanza (0 = l'unità stessa).
create function unit_chain_at(p_unit uuid, p_at timestamptz) returns table (unit_id uuid, depth int)
language sql stable as $$
  with recursive t as (select * from org_units_at(p_at)),
  c(id, depth) as (
    select p_unit, 0
    union all
    select t.parent_id, c.depth + 1 from t join c on t.id = c.id where t.parent_id is not null and c.depth < 64
  ) select id, depth from c
$$;

-- L'unità e quelle sotto di lei in un istante.
create function unit_subtree_at(p_unit uuid, p_at timestamptz) returns setof uuid
language sql stable as $$
  with recursive t as (select * from org_units_at(p_at)),
  s(id) as (select p_unit union select t.id from t join s on t.parent_id = s.id)
  select id from s
$$;

-- Chi in un istante leggeva il lavoro delle unità indicate per un incarico sull'unità, perché ne era
-- responsabile o per l'appartenenza: in p_units vale ogni incarico, in p_sub_units solo quelli che
-- comprendono le sotto-unità. Contano solo gli interni, come nel perimetro; i gruppi contano con i membri
-- di oggi, perché la storia dei gruppi non c'è.
create function unit_readers_at(p_units uuid[], p_sub_units uuid[], p_at timestamptz)
returns table (member_id uuid, kind text, unit_id uuid, role_name text)
language sql stable as $$
  with t as (select * from org_units_at(p_at)),
  holders as (
    select ra.id, ra.unit_id, r.name, h.member_id from role_assignments ra
    join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
    cross join lateral (
      select ra.member_id where ra.member_id is not null
      union select g.m from group_effective_members(ra.group_id) g(m) where ra.group_id is not null
      union select um.member_id from unit_members um
        where ra.holder_unit_id is not null and um.created_at <= p_at and (um.valid_to is null or um.valid_to >= p_at::date)
          and (um.unit_id = ra.holder_unit_id or (ra.holder_include_sub and um.unit_id in (select unit_subtree_at(ra.holder_unit_id, p_at))))
    ) h(member_id)
    where ra.unit_id is not null and ra.valid_from <= p_at and coalesce(ra.expires_at, 'infinity') > p_at
      and r.permissions && array['*', 'element.read']
      and (ra.unit_id = any(p_units) or (ra.include_sub and ra.unit_id = any(p_sub_units)))
  )
  select x.member_id, x.kind, x.unit_id, x.role_name from (
    select h.member_id, 'assignment' as kind, h.unit_id, h.name as role_name from holders h
    union all
    select t.manager_id, 'manager', t.id, null from t
    where t.manager_id is not null and (t.id = any(p_units) or t.id = any(p_sub_units))
    union all
    select um.member_id, 'membership', um.unit_id, r.name from unit_members um
    join t on t.id = um.unit_id
    join roles r on r.tenant_id = um.tenant_id and r.id = t.member_role_id
    where (um.unit_id = any(p_units) or um.unit_id = any(p_sub_units)) and um.created_at <= p_at
      and (um.valid_to is null or um.valid_to >= p_at::date) and r.permissions && array['*', 'element.read']
  ) x where exists (select from members m where m.id = x.member_id and m.member_type = 'standard')
$$;

-- Una condivisione con un'unità apre l'oggetto condiviso e ciò che contiene anche dentro una richiesta o un
-- progetto riservato: la fa solo chi è nel pubblico della riservata e scrive sull'unità responsabile. Non
-- apre la radice riservata né gli oggetti accanto, perché shared_read si eredita solo verso il basso.
create function conf_shared_ok(p_shared uuid[], p_member uuid) returns boolean language sql stable as $$
  select p_member is not null and cardinality(p_shared) > 0
    and p_shared && unit_reach(perimeter_units(p_member, 'element.read'))
$$;
