-- Le date dell'affidamento sono giorni: l'inizio è il primo giorno valido, la fine il primo giorno che non lo è più.
-- name: ListSuppliers :many
select s.id::text as id, s.name, s.note, s.archived, s.created_at,
  (select count(*) from unit_members sm join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
     where sm.unit_id = s.id and m.status in ('active', 'invited'))::int as people,
  (select count(distinct sa.element_id) from role_assignments sa where sa.holder_unit_id = s.id and sa.role_id = (select id from roles where key = 'supplier')
     and assignment_active(sa.valid_from, sa.expires_at))::int as active_apps,
  case when true then (select to_char(min(sa.expires_at), 'YYYY-MM-DD') from role_assignments sa where sa.holder_unit_id = s.id
     and sa.role_id = (select id from roles where key = 'supplier') and sa.revoked_at is null and sa.expires_at > now()) end as next_end_date
from org_units s
where s.kind = 'supplier' order by s.archived, lower(s.name);

-- name: SupplierByID :one
select s.id::text as id, s.name, s.note, s.archived, s.created_at,
  (select count(*) from unit_members sm join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
     where sm.unit_id = s.id and m.status in ('active', 'invited'))::int as people,
  (select count(distinct sa.element_id) from role_assignments sa where sa.holder_unit_id = s.id and sa.role_id = (select id from roles where key = 'supplier')
     and assignment_active(sa.valid_from, sa.expires_at))::int as active_apps,
  case when true then (select to_char(min(sa.expires_at), 'YYYY-MM-DD') from role_assignments sa where sa.holder_unit_id = s.id
     and sa.role_id = (select id from roles where key = 'supplier') and sa.revoked_at is null and sa.expires_at > now()) end as next_end_date
from org_units s
where s.kind = 'supplier' and s.id = sqlc.arg(id);

-- name: SupplierByIDText :one
select s.id::text as id, s.name, s.note, s.archived, s.created_at,
  (select count(*) from unit_members sm join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
     where sm.unit_id = s.id and m.status in ('active', 'invited'))::int as people,
  (select count(distinct sa.element_id) from role_assignments sa where sa.holder_unit_id = s.id and sa.role_id = (select id from roles where key = 'supplier')
     and assignment_active(sa.valid_from, sa.expires_at))::int as active_apps,
  case when true then (select to_char(min(sa.expires_at), 'YYYY-MM-DD') from role_assignments sa where sa.holder_unit_id = s.id
     and sa.role_id = (select id from roles where key = 'supplier') and sa.revoked_at is null and sa.expires_at > now()) end as next_end_date
from org_units s
where s.kind = 'supplier' and s.id::text = sqlc.arg(id)::text;

-- name: CreateSupplier :one
insert into org_units (tenant_id, name, kind, note, visibility) values (app_tenant(), sqlc.arg(name), 'supplier', sqlc.arg(note), 'restricted') returning id::text;

-- name: SupplierPeople :many
select m.id::text as id, m.display_name, coalesce(m.email, '')::text as email, m.status
from unit_members sm join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
where sm.unit_id = sqlc.arg(supplier_id) order by m.status = 'active' desc, lower(m.display_name);

-- name: LockSupplier :one
select id::text from org_units where kind = 'supplier' and id::text = sqlc.arg(id)::text for update;

-- name: RenameSupplier :exec
update org_units set name = sqlc.arg(name) where kind = 'supplier' and id = sqlc.arg(id);

-- name: SetSupplierNote :exec
update org_units set note = sqlc.arg(note) where kind = 'supplier' and id = sqlc.arg(id);

-- name: SetSupplierArchived :exec
update org_units set archived = sqlc.arg(archived) where kind = 'supplier' and id = sqlc.arg(id);

-- name: SupplierIsArchived :one
select archived from org_units where kind = 'supplier' and id::text = sqlc.arg(id)::text;

-- name: SupplierIDAndArchived :one
select id::text as id, archived from org_units where kind = 'supplier' and id::text = sqlc.arg(id)::text;

-- name: ResolveApplication :one
select e.id::text from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where (e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text))) and e.deleted_at is null;

-- name: DatabaseToday :one
select to_char(current_date, 'YYYY-MM-DD')::text;

-- name: SupplierOfMember :one
select s.name from unit_members sm join org_units s on s.tenant_id = sm.tenant_id and s.id = sm.unit_id
where s.kind = 'supplier' and sm.member_id = sqlc.arg(member_id)::uuid;
