-- name: PreviewMemberType :one
select member_type from members where id = sqlc.arg(id) and status = 'active'
   and member_type <> 'supplier' and account_id is not null and (access_until is null or access_until > now());

-- name: PreviewMemberships :many
select ('idp:' || idp_group_id::text)::text from idp_group_members where member_id = sqlc.arg(member_id)::uuid
 union select ('local:' || group_id::text)::text from group_members where member_id = sqlc.arg(member_id)::uuid order by 1;

-- name: PreviewSources :many
select distinct concat_ws(' → ', g.name, r.name, sp.name)::text
  from role_assignments a join roles r on r.tenant_id = a.tenant_id and r.id = a.role_id
  left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
  left join spaces sp on sp.tenant_id = a.tenant_id and sp.id = a.space_id
  where a.element_id is null and a.unit_id is null and a.discovery_id is null and a.config_kind is null and (a.member_id = sqlc.arg(member_id)::uuid or a.group_id in (select member_groups(sqlc.arg(member_id)::uuid))) order by 1;

-- name: PreviewObjectRoles :many
select (concat_ws(' → ', g.name, r.name) || ' (' || count(distinct sh.element_id) || ')')::text
  from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
  join elements e on e.id = sh.element_id and e.tenant_id = sh.tenant_id and e.deleted_at is null
  left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
  where sh.element_id is not null and (sh.member_id = sqlc.arg(member_id)::uuid or sh.group_id in (select member_groups(sqlc.arg(member_id)::uuid)))
  group by g.name, r.name order by 1;

-- name: IdPGroupMapped :one
select exists (select 1 from idp_group_mappings where idp_group_id = sqlc.arg(idp_group_id));

-- name: LocalGroupPreviewable :one
select exists (select 1 from groups g where g.id = sqlc.arg(id) and g.system_kind is null
      and not exists (select 1 from idp_group_mappings where group_id = g.id));

-- name: InsertPreviewIdPGroup :exec
insert into idp_groups (tenant_id, id, external_id, source) values (app_tenant(), sqlc.arg(id), sqlc.arg(external_id), 'manual');

-- name: InsertPreviewMapping :exec
insert into idp_group_mappings (tenant_id, idp_group_id, group_id) values (app_tenant(), sqlc.arg(idp_group_id), sqlc.arg(group_id)::uuid);

-- name: DeletePreviewMembership :exec
delete from idp_group_members where idp_group_id = sqlc.arg(idp_group_id) and member_id = sqlc.arg(member_id);

-- name: InsertPreviewMembership :exec
insert into idp_group_members (tenant_id, idp_group_id, member_id) values (app_tenant(), sqlc.arg(idp_group_id), sqlc.arg(member_id));
