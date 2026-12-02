-- Riservatezza della singola richiesta (docs/sviluppo/riservatezza.md). Una richiesta si marca
-- «riservata» con un elenco di persone e gruppi (la tabella element_visibility, dalla 0001, mai
-- usata fino a oggi). La riservatezza passa ai figli (impatti, lavoro...): ogni elemento porta
-- la radice riservata da cui dipende, così il filtro è una sola colonna, senza ricorsioni.
-- Non è RLS: la RLS resta l'isolamento tra organizzazioni.

alter table elements add column confidential_root_id uuid;
create index elements_confidential_idx on elements (tenant_id, confidential_root_id)
  where confidential_root_id is not null;

-- Chi vede la radice riservata p_root: chi l'ha creata o segnalata, i suoi stakeholder, le persone
-- e i gruppi dell'elenco (con ereditarietà dei gruppi), l'amministratore e l'auditor. Senza membro
-- (lavoro di sistema) vede tutto. Security invoker: gira sotto la RLS del tenant.
create or replace function conf_can_see(p_root uuid, p_member uuid) returns boolean
language sql stable cost 200 as $$
  select p_root is null or p_member is null
    or exists (select 1 from elements r where r.id = p_root
               and (r.reporter_id = p_member or r.created_by = p_member))
    or exists (select 1 from stakeholders sh where sh.element_id = p_root
               and (sh.member_id = p_member or sh.group_id in (select member_groups(p_member))))
    or exists (select 1 from element_visibility ev where ev.element_id = p_root
               and (ev.member_id = p_member or ev.group_id in (select member_groups(p_member))))
    or exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
               where ra.space_id is null and ro.permissions && array['*', 'tenant.admin', 'audit.read']
                 and (ra.member_id = p_member or ra.group_id in (select member_groups(p_member))))
$$;

-- La persona che sta guardando è in app.viewer (impostato dall'API per ogni richiesta e dal lavoro
-- in background per conto di una persona). Vuoto = nessuna persona: lavoro di sistema.
create or replace function conf_viewer() returns uuid language sql stable as $$
  select nullif(current_setting('app.viewer', true), '')::uuid
$$;

create or replace function conf_viewer_ok(p_root uuid) returns boolean language sql stable cost 200 as $$
  select p_root is null or conf_can_see(p_root, conf_viewer())
$$;

-- Radici riservate che la persona non vede (poche: si calcolano una volta per ricerca).
create or replace function conf_hidden_roots(p_member uuid) returns setof uuid
language sql stable as $$
  select e.id from elements e
  where e.confidential_root_id = e.id and p_member is not null and not conf_can_see(e.id, p_member)
$$;

-- Il figlio eredita la radice del genitore; chi cambia genitore prende la radice del nuovo genitore
-- (una radice marcata resta tale), e con lui la prendono i discendenti.
create or replace function elements_conf_root() returns trigger language plpgsql as $$
declare
  v_root uuid;
begin
  if tg_op = 'INSERT' then
    if new.parent_id is not null and new.confidential_root_id is null then
      select p.confidential_root_id into new.confidential_root_id
        from elements p where p.tenant_id = new.tenant_id and p.id = new.parent_id;
    end if;
    return new;
  end if;
  if new.parent_id is not distinct from old.parent_id then
    return new;
  end if;
  -- Una richiesta marcata resta la radice di sé stessa ovunque vada: il suo elenco vale sempre
  -- e nessuna propagazione dal nuovo genitore lo cancella (radice annidata).
  if old.confidential_root_id = old.id then
    return new;
  end if;
  v_root := null;
  if new.parent_id is not null then
    select p.confidential_root_id into v_root from elements p
      where p.tenant_id = new.tenant_id and p.id = new.parent_id;
  end if;
  new.confidential_root_id := v_root;
  return new;
end $$;

create trigger elements_conf_root_ins before insert on elements
  for each row when (new.parent_id is not null) execute function elements_conf_root();
create trigger elements_conf_root_upd before update of parent_id on elements
  for each row execute function elements_conf_root();

create or replace function elements_conf_root_after() returns trigger language plpgsql as $$
begin
  if new.confidential_root_id is distinct from old.confidential_root_id then
    -- I discendenti prendono la radice nuova, tranne le radici annidate e ciò che sta sotto.
    with recursive d(id) as (
      select c.id from elements c where c.tenant_id = new.tenant_id and c.parent_id = new.id
        and c.confidential_root_id is distinct from c.id
      union
      select c.id from elements c join d on c.parent_id = d.id where c.tenant_id = new.tenant_id
        and c.confidential_root_id is distinct from c.id
    )
    update elements e set confidential_root_id = new.confidential_root_id
      from d where e.id = d.id and e.tenant_id = new.tenant_id;
  end if;
  return null;
end $$;
create trigger elements_conf_root_after after update of parent_id on elements
  for each row when (new.confidential_root_id is distinct from old.confidential_root_id)
  execute function elements_conf_root_after();
