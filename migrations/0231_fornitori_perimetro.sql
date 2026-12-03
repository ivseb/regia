-- Fornitori delegati e perimetro per applicazione (DevSecOps, passo 1).
--
-- Un fornitore è un'organizzazione esterna a cui l'azienda affida applicazioni. Le sue persone
-- sono membri di tipo «supplier»: entrano in Regia, ma vedono e fanno solo ciò che riguarda le
-- applicazioni affidate al loro fornitore, finché l'affidamento è in corso.
--
-- Il confine è «nega tutto tranne»: un membro fornitore non ha ruoli né gruppi (lo impedisce il
-- database), quindi nessun permesso dell'organizzazione; l'API lascia passare solo un elenco
-- chiuso di percorsi (accesso, profilo, notifiche, portale del fornitore) e il portale filtra
-- tutto con perimeter_apps(). Le notifiche fuori perimetro non nascono nemmeno: niente email.
-- La responsabilità resta al team interno: il fornitore esegue, non firma il rischio.

alter table members drop constraint members_member_type_check;
alter table members add constraint members_member_type_check
  check (member_type in ('standard','requester','guest','auditor','service','supplier'));

create table suppliers (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  name text not null check (length(btrim(name)) between 1 and 120),
  note text not null default '' check (length(note) <= 2000),
  archived_at timestamptz,
  created_by uuid,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create unique index suppliers_name_uq on suppliers (tenant_id, lower(btrim(name)));
select enable_tenant_rls('suppliers');

-- Una persona appartiene a un solo fornitore.
create table supplier_members (
  tenant_id uuid not null,
  supplier_id uuid not null,
  member_id uuid not null,
  created_at timestamptz not null default now(),
  primary key (tenant_id, member_id),
  foreign key (tenant_id, supplier_id) references suppliers (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade
);
create index on supplier_members (tenant_id, supplier_id);
select enable_tenant_rls('supplier_members');

-- Affidamento di un'applicazione a un fornitore: sempre con una fine (al massimo un anno), poi
-- si rinnova. Scaduto o revocato, il perimetro si chiude da solo alla richiesta successiva.
create table supplier_assignments (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  supplier_id uuid not null,
  application_element_id uuid not null,
  starts_on date not null default current_date,
  ends_on date not null,
  note text not null default '' check (length(note) <= 2000),
  granted_by uuid,
  created_at timestamptz not null default now(),
  revoked_at timestamptz,
  revoked_by uuid,
  revoke_note text not null default '' check (length(revoke_note) <= 2000),
  primary key (tenant_id, id),
  foreign key (tenant_id, supplier_id) references suppliers (tenant_id, id) on delete cascade,
  foreign key (tenant_id, application_element_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, granted_by) references members (tenant_id, id) on delete set null (granted_by),
  foreign key (tenant_id, revoked_by) references members (tenant_id, id) on delete set null (revoked_by),
  constraint supplier_assignments_period check (ends_on > starts_on and ends_on <= starts_on + 366)
);
create unique index supplier_assignments_open_uq on supplier_assignments (tenant_id, supplier_id, application_element_id)
  where revoked_at is null;
create index on supplier_assignments (tenant_id, application_element_id);
select enable_tenant_rls('supplier_assignments');

-- Applicazioni nel perimetro del membro: affidate al suo fornitore, non revocate, nel periodo,
-- con fornitore e membro attivi. Vuoto per chi non è un fornitore.
create or replace function perimeter_apps(p_member uuid) returns setof uuid
language sql stable as $$
  select distinct sa.application_element_id
  from supplier_members sm
  join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
       and m.member_type = 'supplier' and m.status = 'active'
       and (m.access_until is null or m.access_until > now())
  join suppliers s on s.tenant_id = sm.tenant_id and s.id = sm.supplier_id and s.archived_at is null
  join supplier_assignments sa on sa.tenant_id = sm.tenant_id and sa.supplier_id = sm.supplier_id
       and sa.revoked_at is null and current_date >= sa.starts_on and current_date < sa.ends_on
  where sm.member_id = p_member
$$;

-- Un fornitore non ha ruoli: sono la porta verso i permessi dell'organizzazione.
create or replace function supplier_no_roles() returns trigger language plpgsql as $$
begin
  if new.member_id is not null and exists (
       select 1 from members m where m.tenant_id = new.tenant_id and m.id = new.member_id and m.member_type = 'supplier') then
    raise exception 'un membro fornitore non riceve ruoli né gruppi' using errcode = 'P0001', hint = 'supplier.no_roles';
  end if;
  return new;
end $$;
create trigger role_assignments_supplier before insert or update of member_id on role_assignments
  for each row execute function supplier_no_roles();

-- Nei gruppi un fornitore non entra, senza errore: la sincronizzazione dei gruppi del fornitore di
-- identità (idp_reconcile) non deve fallire per lui; l'amministrazione lo spiega prima (admin/groups.go).
create or replace function supplier_no_groups() returns trigger language plpgsql as $$
begin
  if exists (select 1 from members m where m.tenant_id = new.tenant_id and m.id = new.member_id and m.member_type = 'supplier') then
    return null;
  end if;
  return new;
end $$;
create trigger group_members_supplier before insert or update of member_id on group_members
  for each row execute function supplier_no_groups();

-- Diventare fornitore toglie ruoli e gruppi; chi ha ruoli o gruppi non diventa fornitore di nascosto.
create or replace function members_supplier_type() returns trigger language plpgsql as $$
begin
  if new.member_type = 'supplier' and old.member_type is distinct from 'supplier' then
    delete from role_assignments where tenant_id = new.tenant_id and member_id = new.id;
    delete from group_members where tenant_id = new.tenant_id and member_id = new.id;
  end if;
  if old.member_type = 'supplier' and new.member_type is distinct from 'supplier' then
    delete from supplier_members where tenant_id = new.tenant_id and member_id = new.id;
  end if;
  return new;
end $$;
create trigger members_supplier_type after update of member_type on members
  for each row execute function members_supplier_type();

-- Solo un membro di tipo fornitore sta in supplier_members.
create or replace function supplier_members_type() returns trigger language plpgsql as $$
begin
  if not exists (select 1 from members m where m.tenant_id = new.tenant_id and m.id = new.member_id and m.member_type = 'supplier') then
    raise exception 'solo un membro di tipo fornitore appartiene a un fornitore' using errcode = 'P0001', hint = 'supplier.member_type';
  end if;
  return new;
end $$;
create trigger supplier_members_type before insert or update on supplier_members
  for each row execute function supplier_members_type();

-- Le notifiche a un fornitore nascono solo per le vulnerabilità delle applicazioni affidate:
-- tutto il resto (commenti, approvazioni, progetti…) non arriva né in Regia né per email.
create or replace function notifications_supplier_filter() returns trigger language plpgsql as $$
begin
  if exists (select 1 from members m where m.tenant_id = new.tenant_id and m.id = new.member_id and m.member_type = 'supplier')
     and not (new.kind = 'vulnerability' and new.element_id is not null
              and new.element_id in (select perimeter_apps(new.member_id))) then
    return null;
  end if;
  return new;
end $$;
create trigger notifications_supplier before insert on notifications
  for each row execute function notifications_supplier_filter();

-- I fornitori usano sempre il secondo fattore (con l'accesso tramite password; con il single
-- sign-on lo garantisce il fornitore di identità).
create or replace function account_mfa_required(p_account uuid) returns boolean
language sql stable security definer set search_path = public, pg_temp as $$
  select exists (
    select 1
    from members m
    join tenants t on t.id = m.tenant_id and t.status = 'active'
    where m.account_id = p_account and m.status = 'active' and m.member_type = 'supplier'
  ) or exists (
    select 1
    from members m
    join tenants t on t.id = m.tenant_id and t.status = 'active'
    join tenant_security ts on ts.tenant_id = m.tenant_id
    where m.account_id = p_account and m.status = 'active'
      and (ts.mfa_policy = 'all' or (ts.mfa_policy = 'admins' and exists (
        select 1 from role_assignments ra
        join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
        where ra.tenant_id = m.tenant_id and ra.space_id is null
          and r.permissions && array['*', 'tenant.admin']
          and (ra.member_id = m.id or ra.group_id in (
            with recursive g(id) as (
              select gm.group_id from group_members gm where gm.tenant_id = m.tenant_id and gm.member_id = m.id
              union
              select p.parent_id from groups p join g on p.tenant_id = m.tenant_id and p.id = g.id
              where p.parent_id is not null and ts.group_inheritance
            ) select id from g)))))
  )
$$;
revoke all on function account_mfa_required(uuid) from public;
grant execute on function account_mfa_required(uuid) to mytrack_app;
