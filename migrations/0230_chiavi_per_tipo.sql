-- Chiavi con prefisso per tipo (docs/come-funziona.md, «Chiave»).
--
-- Fino a qui la chiave di un elemento era sempre «chiave dello spazio - numero» (DEM-12, PRJ-7),
-- composta al volo. Nello spazio Progetti un work package e un progetto avevano la stessa forma
-- (PRJ-7, PRJ-8) e non si capiva cosa fosse. Ora:
--   - il tipo principale di ogni spazio, il lavoro dei team (story, bug, task, epic) e i tipi creati
--     dagli amministratori tengono la chiave dello spazio;
--   - i tipi secondari standard hanno un prefisso fisso e una numerazione propria per
--     organizzazione (WP-1, IMP-1, SPR-1...). La mappa è in Go (engine.RefPrefixes) e qui sotto.
-- La chiave diventa un dato salvato (elements.ref), assegnato da un trigger quando l'elemento
-- riceve il numero (creazione o pubblicazione della bozza). Le chiavi vecchie degli elementi
-- rinumerati restano come alias: link, query salvate e messaggi di commit continuano a funzionare.

-- Prefisso fisso del tipo; null = chiave dello spazio.
alter table element_types add column ref_prefix text check (ref_prefix ~ '^[A-Z][A-Z0-9]{1,9}$');
create unique index element_types_ref_prefix_uq on element_types (tenant_id, ref_prefix) where ref_prefix is not null;

-- Contatore dei tipi con prefisso, per organizzazione e tipo.
create table element_ref_counters (
  tenant_id uuid not null,
  type_id uuid not null,
  next_number bigint not null default 1 check (next_number >= 1),
  primary key (tenant_id, type_id),
  foreign key (tenant_id, type_id) references element_types (tenant_id, id) on delete cascade
);
select enable_tenant_rls('element_ref_counters');

-- La chiave salvata: null per le bozze, come il numero.
alter table elements add column ref text;

-- Le chiavi che un elemento ha avuto prima (rinumerazione): valgono ancora per trovarlo.
create table element_key_aliases (
  tenant_id uuid not null,
  alias text not null,
  element_id uuid not null,
  created_at timestamptz not null default now(),
  primary key (tenant_id, alias),
  foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete cascade
);
create index element_key_aliases_element_idx on element_key_aliases (tenant_id, element_id);
select enable_tenant_rls('element_key_aliases');

-- Le chiavi di oggi, salvate. app.import tiene fermo updated_at (elements_set_updated_at): non è
-- una modifica degli elementi.
select set_config('app.import', 'on', true);
update elements e set ref = s.key || '-' || e.number
from spaces s
where s.tenant_id = e.tenant_id and s.id = e.space_id and e.number is not null;
select set_config('app.import', '', true);

create unique index elements_ref_uq on elements (tenant_id, ref) where ref is not null;

-- space_release_key libera una chiave di spazio che è diventata un prefisso di tipo: lo spazio
-- dell'organizzazione con quella chiave prende la prima chiave libera con un numero in coda (IMP →
-- IMP2, IMP3 se IMP2 è occupata...) e i suoi elementi con la chiave dello spazio la seguono
-- (IMP-3 → IMP2-3), senza toccare updated_at. Le chiavi di prima di questi elementi NON restano
-- come alias: sono le chiavi PREFISSO-n che il tipo con quel prefisso sta per prendere (gli
-- impatti diventano IMP-1, IMP-2...), e per decisione vincono le chiavi del tipo; un alias IMP-3
-- di una pagina accanto alla chiave IMP-3 di un impatto sarebbe ambiguo. Un link o un testo che
-- citava la pagina IMP-3 porta quindi all'impatto IMP-3; le relazioni e le citazioni già salvate
-- (kb_refs) puntano all'elemento e non cambiano. Restituisce la nuova chiave, null se nessuno
-- spazio aveva quella chiave.
create or replace function space_release_key(p_tenant uuid, p_key text) returns text
language plpgsql as $$
declare
  v_import text := current_setting('app.import', true);
  v_space uuid;
  v_key text;
  v_n integer := 2;
begin
  select id into v_space from spaces where tenant_id = p_tenant and key = p_key;
  if v_space is null then
    return null;
  end if;
  loop
    v_key := p_key || v_n;
    exit when not exists (select 1 from spaces where tenant_id = p_tenant and key = v_key);
    v_n := v_n + 1;
  end loop;
  update spaces set key = v_key where tenant_id = p_tenant and id = v_space;
  perform set_config('app.import', 'on', true);
  update elements e set ref = v_key || '-' || e.number
  where e.tenant_id = p_tenant and e.space_id = v_space and e.number is not null
    and e.ref = p_key || '-' || e.number;
  delete from element_key_aliases a using elements e
  where a.tenant_id = p_tenant and e.tenant_id = a.tenant_id and e.id = a.element_id and e.space_id = v_space
    and a.alias ~ ('^' || p_key || '-[0-9]+$');
  perform set_config('app.import', coalesce(v_import, ''), true);
  return v_key;
end $$;

-- element_type_apply_ref_prefix dà il prefisso a un tipo e rinumera i suoi elementi in ordine di
-- creazione (PREFISSO-1, -2...), con la chiave precedente fra gli alias, e imposta il contatore.
-- Uno spazio con la chiave uguale al prefisso viene prima rinominato (space_release_key). Le chiavi
-- PREFISSO-n diventano del tipo: un alias di quella forma di un elemento di un altro tipo si toglie.
-- Idempotente: con lo stesso prefisso già assegnato non fa niente (0). -1 = prefisso non
-- assegnabile, perché è il prefisso di un altro tipo dell'organizzazione (il tipo resta con la
-- chiave dello spazio). Altrimenti il numero di elementi rinumerati.
-- La rinumerazione non è una modifica: updated_at, versione e cronologia non cambiano.
create or replace function element_type_apply_ref_prefix(p_tenant uuid, p_type uuid, p_prefix text) returns integer
language plpgsql as $$
declare
  v_import text := current_setting('app.import', true);
  v_n integer;
begin
  if exists (select 1 from element_types where tenant_id = p_tenant and id = p_type and ref_prefix = p_prefix) then
    return 0;
  end if;
  if exists (select 1 from element_types where tenant_id = p_tenant and ref_prefix = p_prefix and id <> p_type) then
    return -1;
  end if;
  perform space_release_key(p_tenant, p_prefix);
  update element_types set ref_prefix = p_prefix where tenant_id = p_tenant and id = p_type;
  delete from element_key_aliases a using elements e
  where a.tenant_id = p_tenant and a.alias ~ ('^' || p_prefix || '-[0-9]+$')
    and e.tenant_id = a.tenant_id and e.id = a.element_id and e.type_id <> p_type;
  perform set_config('app.import', 'on', true);
  with ranked as (
    select e.id, e.ref, p_prefix || '-' || row_number() over (order by e.created_at, e.number, e.id) as nref
    from elements e
    where e.tenant_id = p_tenant and e.type_id = p_type and e.number is not null
  ), old as (
    insert into element_key_aliases (tenant_id, alias, element_id)
    select p_tenant, r.ref, r.id from ranked r where r.ref is not null and r.ref <> r.nref
    on conflict do nothing
  )
  update elements e set ref = r.nref
  from ranked r
  where e.tenant_id = p_tenant and e.id = r.id and e.ref is distinct from r.nref;
  get diagnostics v_n = row_count;
  perform set_config('app.import', coalesce(v_import, ''), true);
  insert into element_ref_counters (tenant_id, type_id, next_number)
  values (p_tenant, p_type, 1 + (select count(*) from elements where tenant_id = p_tenant and type_id = p_type and number is not null))
  on conflict (tenant_id, type_id) do update set next_number = greatest(element_ref_counters.next_number, excluded.next_number);
  return v_n;
end $$;

-- Le chiavi di spazio uguali a un prefisso diventano libere in ogni organizzazione, anche dove il
-- tipo con quel prefisso non c'è: da qui in poi sono riservate (engine.ReservedSpaceKey). Esempio:
-- uno spazio «IMP» con le pagine IMP-1...IMP-8 diventa «IMP2» con IMP2-1...IMP2-8, e IMP-1...
-- sono le chiavi degli impatti rinumerati qui sotto (le pagine non le tengono come alias).
select space_release_key(s.tenant_id, s.key)
from spaces s
where s.key in ('IMP', 'REQ', 'VAL', 'DER', 'PRG', 'WP', 'ATT', 'MS', 'CR', 'DLV', 'SAL',
                'BIA', 'CAP', 'AST', 'TRS', 'EVI', 'SPR', 'TC')
order by s.tenant_id, s.key;

-- I tipi secondari standard di ogni organizzazione esistente.
select element_type_apply_ref_prefix(t.tenant_id, t.id, m.prefix)
from element_types t
join (values
  ('impact', 'IMP'), ('requirement', 'REQ'), ('review', 'VAL'), ('exception', 'DER'),
  ('program', 'PRG'), ('work_package', 'WP'), ('plan_activity', 'ATT'), ('milestone', 'MS'),
  ('change_request', 'CR'), ('deliverable', 'DLV'), ('progress_claim', 'SAL'),
  ('bia', 'BIA'), ('capability', 'CAP'), ('logical_asset', 'AST'), ('resilience_test', 'TRS'),
  ('evidence', 'EVI'), ('sprint', 'SPR'), ('test_case', 'TC')
) m(key, prefix) on m.key = t.key
order by t.tenant_id, m.prefix;

-- La chiave di un elemento che riceve il numero (creazione, pubblicazione della bozza) o che cambia
-- spazio o tipo. Una chiave già scritta all'inserimento (copia, ripristino) resta com'è.
create or replace function elements_assign_ref() returns trigger language plpgsql as $$
declare
  v_prefix text;
  v_ref text;
  v_n bigint;
begin
  if new.number is null then
    new.ref := null;
    return new;
  end if;
  if tg_op = 'INSERT' and new.ref is not null then
    return new;
  end if;
  if tg_op = 'UPDATE' and old.ref is not null and new.number is not distinct from old.number
     and new.space_id = old.space_id and new.type_id = old.type_id then
    return new;
  end if;
  select t.ref_prefix into v_prefix from element_types t where t.tenant_id = new.tenant_id and t.id = new.type_id;
  if v_prefix is not null then
    if tg_op = 'UPDATE' and old.ref is not null and old.ref like v_prefix || '-%' then
      return new; -- stesso prefisso (es. cambio di spazio): la chiave non cambia
    end if;
    loop
      insert into element_ref_counters (tenant_id, type_id, next_number) values (new.tenant_id, new.type_id, 2)
      on conflict (tenant_id, type_id) do update set next_number = element_ref_counters.next_number + 1
      returning next_number - 1 into v_n;
      v_ref := v_prefix || '-' || v_n;
      exit when not exists (select 1 from elements where tenant_id = new.tenant_id and ref = v_ref)
        and not exists (select 1 from element_key_aliases where tenant_id = new.tenant_id and alias = v_ref);
    end loop;
  else
    select s.key || '-' || new.number into v_ref from spaces s where s.tenant_id = new.tenant_id and s.id = new.space_id;
  end if;
  if tg_op = 'UPDATE' and old.ref is not null and old.ref <> v_ref then
    insert into element_key_aliases (tenant_id, alias, element_id) values (new.tenant_id, old.ref, new.id)
    on conflict do nothing;
  end if;
  delete from element_key_aliases where tenant_id = new.tenant_id and alias = v_ref and element_id = new.id;
  new.ref := v_ref;
  return new;
end $$;

create trigger elements_ref before insert or update of number, space_id, type_id on elements
  for each row execute function elements_assign_ref();

-- element_ref_id trova l'elemento di una chiave dell'organizzazione corrente: prima la chiave
-- di oggi, poi gli alias (le chiavi di prima). Null se non esiste.
create or replace function element_ref_id(p_ref text) returns uuid language sql stable as $$
  select id from (
    select e.id, 0 as o from elements e where e.tenant_id = app_tenant() and e.ref = upper(btrim(p_ref))
    union all
    select a.element_id, 1 from element_key_aliases a where a.tenant_id = app_tenant() and a.alias = upper(btrim(p_ref))
  ) x order by o limit 1
$$;
