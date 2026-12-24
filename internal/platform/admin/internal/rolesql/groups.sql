-- name: ListGroups :many
select g.id, g.name, (g.system_kind is not null)::bool as system, g.created_at,
  exists (select 1 from idp_group_mappings mp where mp.group_id = g.id) as idp_managed,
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
from groups g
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
