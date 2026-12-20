-- Livelli di chi ha un ruolo per l'oggetto, dal più vicino al più lontano: l'oggetto, l'unità responsabile,
-- le unità sopra, l'organizzazione. Serve a far salire un passo quando al livello trovato nessuno può
-- firmare per la separazione dei compiti (internal/engine/approval/signer_climb.go).
create function role_signer_levels(p_element uuid, p_role_key text) returns table(level text, unit_id uuid, ord int)
    language sql stable
    as $$
  with recursive up(id, depth) as (
    select e.unit_id, 0 from elements e where e.id = p_element and e.unit_id is not null
    union all
    select u.parent_id, up.depth + 1 from up join org_units u on u.id = up.id
    where u.parent_id is not null and up.depth < 50
  ), role as (select id from roles where key = p_role_key),
  cand(ord, level, unit_id) as (
    select -1, 'element', null::uuid
    union all select up.depth, case when up.depth = 0 then 'unit' else 'unit_sub' end, up.id from up
    union all select 1000000, 'org', null::uuid
  )
  select c.level, c.unit_id, c.ord from cand c, role
  where exists (select from signer_holders(p_element, role.id, c.level, c.unit_id))
  order by c.ord
$$;

create or replace function role_signer_level(p_element uuid, p_role_key text) returns table(level text, unit_id uuid)
    language sql stable
    as $$
  select l.level, l.unit_id from role_signer_levels(p_element, p_role_key) l order by l.ord limit 1
$$;

-- Il livello da cui il passo è salito, per dire sul passo perché firma qualcuno più in alto.
alter table approval_steps
    add column approver_level_from text,
    add column approver_level_from_unit_id uuid,
    add constraint approval_steps_approver_level_from_check
        check (approver_level_from = any (array['element', 'unit', 'unit_sub', 'org'])),
    add constraint approval_steps_tenant_id_approver_level_from_unit_id_fkey
        foreign key (tenant_id, approver_level_from_unit_id) references org_units(tenant_id, id)
        on delete set null (approver_level_from_unit_id);

create index approval_steps_tenant_id_approver_level_from_unit_id_idx
    on approval_steps (tenant_id, approver_level_from_unit_id) where approver_level_from_unit_id is not null;
