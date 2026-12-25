-- name: ListGroups :many
select g.id, g.name, (g.system_kind is not null)::bool as system, g.created_at,
  exists (select 1 from idp_group_mappings mp where mp.group_id = g.id) as idp_managed,
  -- In attesa: scritto a mano e mai arrivato dalla rubrica aziendale.
  coalesce((select jsonb_agg(jsonb_build_object('mapping_id', mp.id, 'name', coalesce(nullif(ig.display_name, ''), ig.external_id),
              'waiting', ig.source = 'manual' and not exists (select 1 from idp_group_members im where im.idp_group_id = ig.id))
              order by lower(ig.external_id))
            from idp_group_mappings mp join idp_groups ig on ig.tenant_id = mp.tenant_id and ig.id = mp.idp_group_id
            where mp.group_id = g.id), '[]') as corporate,
  coalesce(g.source_unit_id::text, '')::text as unit_id, coalesce(su.name, '')::text as unit_name, g.source_unit_sub as unit_sub,
  coalesce((select jsonb_agg(jsonb_build_object('id', m.id, 'name', m.display_name, 'status', m.status, 'assignment_id', '') order by lower(m.display_name))
            from group_members gm join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
            where gm.group_id = g.id and m.status <> 'anonymized'), '[]') as members,
  coalesce((select jsonb_agg(jsonb_build_object('assignment_id', ra.id, 'id', r.id, 'name', r.name) order by lower(r.name))
            from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
            where ra.group_id = g.id and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null), '[]') as roles,
  coalesce((select jsonb_agg(distinct p.name) from process_definitions p
            join process_versions v on v.tenant_id = p.tenant_id and v.process_id = p.id and v.status in ('published', 'draft')
            where not p.archived and exists (select 1 from jsonb_path_query(v.definition, 'lax $.**.group') x
                                             where jsonb_typeof(x) = 'string' and lower(x #>> '{}') = lower(g.name))), '[]') as processes,
  coalesce((select jsonb_agg(dr.name order by dr.ordinal) from document_plan_rows dr
            where not dr.archived and g.id in (dr.author_group_id, dr.approver_group_id)), '[]') as documents,
  (select count(distinct sh.element_id) from role_assignments sh where sh.group_id = g.id and sh.element_id is not null) as elements,
  (select count(*) from approval_step_assignees asg join approval_steps st on st.tenant_id = asg.tenant_id and st.id = asg.step_id
   where asg.group_id = g.id and st.decision = 'pending') as approvals
from groups g left join org_units su on su.tenant_id = g.tenant_id and su.id = g.source_unit_id
order by g.system_kind is null, lower(g.name);

-- name: GroupUsage :one
select g.name, (g.system_kind is not null)::bool as system,
  coalesce((select jsonb_agg(distinct p.name) from process_definitions p
            join process_versions v on v.tenant_id = p.tenant_id and v.process_id = p.id and v.status in ('published', 'draft')
            where not p.archived and exists (select 1 from jsonb_path_query(v.definition, 'lax $.**.group') x
                                             where jsonb_typeof(x) = 'string' and lower(x #>> '{}') = lower(g.name))), '[]') as processes,
  coalesce((select jsonb_agg(dr.name order by dr.ordinal) from document_plan_rows dr
            where not dr.archived and g.id in (dr.author_group_id, dr.approver_group_id)), '[]') as documents,
  (select count(distinct sh.element_id) from role_assignments sh where sh.group_id = g.id and sh.element_id is not null) as elements,
  (select count(*) from approval_step_assignees asg join approval_steps st on st.tenant_id = asg.tenant_id and st.id = asg.step_id
   where asg.group_id = g.id and st.decision = 'pending') as approvals
from groups g where g.id = sqlc.arg(id);

-- name: InsertGroup :exec
insert into groups (tenant_id, id, name) values (app_tenant(), sqlc.arg(id), sqlc.arg(name));

-- name: RenameGroup :exec
update groups set name = sqlc.arg(name) where id = sqlc.arg(id);

-- name: CountGroupMembers :one
select count(*) from group_members where group_id = sqlc.arg(group_id);

-- name: DeleteGroup :exec
delete from groups where id = sqlc.arg(id);

-- name: SupplierMemberExists :one
select exists (select 1 from members where id = sqlc.arg(id) and member_type = 'supplier');

-- name: InsertGroupMember :execrows
insert into group_members (tenant_id, group_id, member_id)
select app_tenant(), sqlc.arg(group_id)::uuid, m.id from members m where m.id = sqlc.arg(member_id) and m.status <> 'anonymized'
on conflict do nothing;

-- name: GroupMemberExists :one
select exists (select 1 from group_members where group_id = sqlc.arg(group_id) and member_id = sqlc.arg(member_id));

-- name: OrganizationRoles :many
select id, name, coalesce(key, '')::text as key from roles where 'org' = any(scopes) order by lower(name);

-- name: GroupIDByName :one
select id, (system_kind is not null)::bool as system from groups where lower(name) = lower(sqlc.arg(name)::text);

-- name: GroupSource :one
select (g.system_kind is not null)::bool as system, coalesce(g.source_unit_id::text, '')::text as unit_id, g.source_unit_sub as unit_sub,
  exists (select 1 from idp_group_mappings mp where mp.group_id = g.id) as corporate
from groups g where g.id = sqlc.arg(id) for update of g;

-- name: UnitForGroup :one
select id::text as id from org_units where kind <> 'supplier' and not archived
  and (id::text = sqlc.arg(ref)::text or lower(code) = lower(sqlc.arg(ref)::text) or lower(name) = lower(sqlc.arg(ref)::text))
order by (id::text = sqlc.arg(ref)::text) desc, (lower(code) = lower(sqlc.arg(ref)::text)) desc, id limit 1;

-- name: SetGroupUnit :exec
update groups set source_unit_id = sqlc.narg(unit_id)::uuid, source_unit_sub = sqlc.arg(unit_sub) where id = sqlc.arg(id);

-- name: DeleteGroupMappings :exec
delete from idp_group_mappings where group_id = sqlc.arg(group_id)::uuid;

-- name: SyncUnitGroup :exec
select sync_unit_groups(app_tenant(), sqlc.arg(group_id)::uuid, null);

-- name: GroupUnitDiff :many
-- Chi entrerebbe nel gruppo e chi ne uscirebbe prendendo le persone da un'unità.
with next as (select member_id from group_unit_people(app_tenant(), sqlc.arg(unit_id)::uuid, sqlc.arg(unit_sub)::boolean)),
now as (select member_id from group_members where group_id = sqlc.arg(group_id)::uuid)
select m.display_name as name, (n.member_id is not null)::bool as joins
from next n full join now c on c.member_id = n.member_id join members m on m.id = coalesce(n.member_id, c.member_id)
where n.member_id is null or c.member_id is null
order by lower(m.display_name);

-- name: RoleHeldByUnitGroup :one
select exists (select 1 from role_assignments ra join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
  where ra.role_id = sqlc.arg(role_id)::uuid and g.source_unit_id is not null);

-- name: GroupMemberIDs :many
select member_id from group_members where group_id = sqlc.arg(group_id)::uuid;
