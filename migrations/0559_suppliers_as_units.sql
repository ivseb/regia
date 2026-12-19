-- I fornitori diventano unità dell'albero di tipo «supplier»: le loro persone ne sono membri e l'affidamento
-- di un'applicazione è un incarico del ruolo «Fornitore» sull'applicazione, con titolare l'unità e una
-- scadenza. Un incarico revocato resta nella storia con chi l'ha revocato e il motivo. Le persone esterne
-- non ricevono incarichi su unità: il tetto vale anche se un incarico arrivasse lì per errore.

alter table org_units drop constraint org_units_kind_check,
  add constraint org_units_kind_check check (kind in ('company', 'division', 'department', 'team', 'program', 'supplier')),
  add column note text not null default '' check (length(note) <= 2000);
create unique index org_units_supplier_name_uq on org_units (tenant_id, lower(btrim(name))) where kind = 'supplier';

alter table role_assignments add column revoked_at timestamptz, add column revoked_by uuid,
  add column revoke_reason text check (revoke_reason is null or length(revoke_reason) <= 2000),
  add constraint role_assignments_revoked_by_fk foreign key (tenant_id, revoked_by) references members(tenant_id, id) on delete set null (revoked_by);
create index role_assignments_tenant_id_revoked_by_idx on role_assignments (tenant_id, revoked_by) where revoked_by is not null;
drop index role_assignments_object_uq;
create unique index role_assignments_object_uq on role_assignments
  (tenant_id, element_id, role_id, coalesce(member_id, group_id, holder_unit_id)) where element_id is not null and revoked_at is null;

do $$
declare t uuid;
begin
  for t in select id from tenants loop
    perform set_config('app.tenant_id', t::text, true);
    insert into roles (tenant_id, key, name, permissions, scopes, delegable)
    select t, 'supplier', case when exists (select from tenant_language where tenant_id = t and locale = 'en')
      then 'Supplier' else 'Fornitore' end, '{}', '{object}', false
    on conflict do nothing;
    insert into org_units (tenant_id, id, name, kind, note, archived, created_at, visibility)
    select tenant_id, id, name, 'supplier', note, archived_at is not null, created_at, 'restricted'
    from suppliers where tenant_id = t;
    insert into unit_members (tenant_id, unit_id, member_id, created_at)
    select tenant_id, supplier_id, member_id, created_at from supplier_members where tenant_id = t;
    insert into role_assignments (tenant_id, id, role_id, holder_unit_id, element_id, valid_from, expires_at, origin,
      reason, granted_by, created_at, revoked_at, revoked_by, revoke_reason)
    select a.tenant_id, a.id, r.id, a.supplier_id, a.application_element_id, a.starts_on::timestamptz,
      case when a.revoked_at is null then a.ends_on::timestamptz else greatest(a.starts_on::timestamptz, least(a.revoked_at, a.ends_on::timestamptz)) end,
      'manual', nullif(left(a.note, 500), ''), a.granted_by, a.created_at, a.revoked_at, a.revoked_by, nullif(a.revoke_note, '')
    from supplier_assignments a join roles r on r.tenant_id = a.tenant_id and r.key = 'supplier'
    where a.tenant_id = t;
  end loop;
end $$;

alter table supplier_security_work drop constraint supplier_security_work_tenant_id_supplier_id_fkey,
  add constraint supplier_security_work_supplier_fk foreign key (tenant_id, supplier_id) references org_units(tenant_id, id);

-- Il perimetro della persona del fornitore: le applicazioni con un incarico «Fornitore» valido oggi, tenuto
-- da un'unità fornitore non archiviata di cui fa parte.
create or replace function perimeter_apps(p_member uuid) returns setof uuid language sql stable as $$
  select distinct ra.element_id from unit_members x
  join members m on m.tenant_id = x.tenant_id and m.id = x.member_id and m.member_type = 'supplier' and m.status = 'active'
    and (m.access_until is null or m.access_until > now())
  join org_units s on s.tenant_id = x.tenant_id and s.id = x.unit_id and s.kind = 'supplier' and not s.archived
  join role_assignments ra on ra.tenant_id = x.tenant_id and ra.holder_unit_id = s.id and ra.element_id is not null
    and assignment_active(ra.valid_from, ra.expires_at)
  join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = 'supplier'
  where x.member_id = p_member and (x.valid_to is null or x.valid_to >= current_date)
$$;

-- I fornitori che oggi hanno in affidamento l'applicazione, per le viste di DevSecOps.
create function app_suppliers(p_app uuid) returns table (id uuid, name text, valid_from timestamptz) language sql stable as $$
  select s.id, s.name, ra.valid_from from role_assignments ra
  join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = 'supplier'
  join org_units s on s.tenant_id = ra.tenant_id and s.id = ra.holder_unit_id and s.kind = 'supplier' and not s.archived
  where ra.element_id = p_app and assignment_active(ra.valid_from, ra.expires_at)
$$;

-- Una persona del fornitore appartiene solo a unità fornitore, e un'unità fornitore ha solo persone esterne.
create function unit_members_external() returns trigger language plpgsql as $$
declare supplier_unit boolean; supplier_person boolean;
begin
  select kind = 'supplier' into supplier_unit from org_units where tenant_id = new.tenant_id and id = new.unit_id;
  select member_type = 'supplier' into supplier_person from members where tenant_id = new.tenant_id and id = new.member_id;
  if coalesce(supplier_unit, false) <> coalesce(supplier_person, false) then
    raise exception 'le persone dei fornitori appartengono solo alla loro unità fornitore' using errcode = 'P0001', hint = 'supplier.member_type';
  end if;
  return new;
end $$;
create trigger unit_members_external before insert or update of unit_id, member_id on unit_members
  for each row execute function unit_members_external();

create or replace function members_supplier_type() returns trigger language plpgsql as $$
begin
  if new.member_type = 'supplier' and old.member_type is distinct from 'supplier' then
    delete from role_assignments where tenant_id = new.tenant_id and member_id = new.id and element_id is null;
    delete from group_members where tenant_id = new.tenant_id and member_id = new.id;
    delete from unit_members x using org_units u where x.tenant_id = new.tenant_id and x.member_id = new.id
      and u.tenant_id = x.tenant_id and u.id = x.unit_id and u.kind <> 'supplier';
  end if;
  if old.member_type = 'supplier' and new.member_type is distinct from 'supplier' then
    delete from unit_members x using org_units u where x.tenant_id = new.tenant_id and x.member_id = new.id
      and u.tenant_id = x.tenant_id and u.id = x.unit_id and u.kind = 'supplier';
  end if;
  return new;
end $$;

-- Il tetto delle persone esterne: nessun permesso da incarichi su unità, qualunque riga ci sia.
create or replace function unit_grants(p_person uuid) returns table (unit_id uuid, include_sub boolean, permissions text[])
language sql stable as $$
  select ra.unit_id, ra.include_sub, r.permissions from role_assignments ra
  join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  where ra.unit_id is not null and assignment_active(ra.valid_from, ra.expires_at) and (select member_internal(p_person))
    and (assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, p_person)
      or (ra.holder_include_sub and ra.holder_unit_id in (select member_unit_tree_ids(p_person)))
      or ra.member_id in (select substituted_members(p_person)))
  union all
  select u.id, true, r.permissions from org_units u
  join roles r on r.tenant_id = u.tenant_id and r.key = 'unit_manager'
  where u.manager_id = p_person and not u.archived and (select member_internal(p_person))
  union all
  select u.id, true, r.permissions from unit_members x
  join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id and not u.archived
  join roles r on r.tenant_id = u.tenant_id and r.id = u.member_role_id
  where x.member_id = p_person and (x.valid_to is null or x.valid_to >= current_date) and (select member_internal(p_person))
$$;

drop table supplier_assignments, supplier_members, suppliers;
drop function supplier_members_type();
