-- name: IdPSettings :one
select provisioning, allowed_domains, groups_claim, groups_separator, department_claim, groups_unreadable_at, updated_at from tenant_idp_settings;

-- name: SCIMActive :one
select exists (select 1 from scim_tokens where revoked_at is null);

-- name: IdPGroups :many
select g.id, g.external_id, g.display_name, g.source, g.updated_at,
  (select count(*) from idp_group_members m where m.idp_group_id = g.id) as members,
  coalesce((select jsonb_agg(jsonb_build_object('id', mp.id, 'group_id', rg.id, 'group_name', rg.name) order by lower(rg.name))
            from idp_group_mappings mp join groups rg on rg.tenant_id = mp.tenant_id and rg.id = mp.group_id
            where mp.idp_group_id = g.id), '[]') as mappings
from idp_groups g
order by not exists (select 1 from idp_group_mappings mp where mp.idp_group_id = g.id), lower(coalesce(nullif(g.display_name, ''), g.external_id))
limit 2000;

-- name: ActiveSCIMTokens :many
select id, name, hint, created_at, last_used_at from scim_tokens where revoked_at is null order by created_at;

-- name: AllMembersRoleNames :one
select coalesce(array_agg(r.name order by r.name), '{}')::text[] from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
where g.system_kind = 'all_members' and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null;

-- name: CountOnlyViewers :one
select count(*) from members m where m.status in ('active', 'invited')
and exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
            where ra.member_id = m.id and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.key = 'viewer')
and not exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
                where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and coalesce(r.key, '') <> 'viewer'
                  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id));

-- name: UpsertIdPSettings :exec
-- L'avviso «gruppi non leggibili» riguarda il campo di prima: se cambia, si aspetta il prossimo accesso.
insert into tenant_idp_settings as s (tenant_id, provisioning, allowed_domains, groups_claim, groups_separator, department_claim, updated_at, updated_by)
values (app_tenant(), sqlc.arg(provisioning), sqlc.arg(allowed_domains), sqlc.arg(groups_claim), sqlc.arg(groups_separator), sqlc.arg(department_claim), now(), sqlc.narg(updated_by))
on conflict (tenant_id) do update set provisioning = excluded.provisioning, allowed_domains = excluded.allowed_domains,
  groups_claim = excluded.groups_claim, groups_separator = excluded.groups_separator, department_claim = excluded.department_claim,
  groups_unreadable_at = case when (s.groups_claim, s.groups_separator) = (excluded.groups_claim, excluded.groups_separator) then s.groups_unreadable_at end,
  updated_at = now(), updated_by = excluded.updated_by;

-- name: InsertManualIdPGroup :exec
insert into idp_groups (tenant_id, id, external_id, display_name, source) values (app_tenant(), sqlc.arg(id), sqlc.arg(external_id), sqlc.arg(display_name), 'manual');

-- name: IdPGroupSourceForUpdate :one
select source from idp_groups where id = sqlc.arg(id) for update;

-- name: MappedGroupIDs :one
select coalesce(array_agg(group_id::text), '{}')::text[] from idp_group_mappings where idp_group_id = sqlc.arg(idp_group_id) and group_id is not null;

-- name: IdPGroupMemberIDs :one
select coalesce(array_agg(member_id::text), '{}')::text[] from idp_group_members where idp_group_id = sqlc.arg(idp_group_id);

-- name: DeleteIdPGroup :exec
delete from idp_groups where id = sqlc.arg(id);

-- name: GroupIsSystem :one
select (system_kind is not null)::bool as system from groups where id = sqlc.arg(id);

-- name: InsertMapping :exec
insert into idp_group_mappings (tenant_id, id, idp_group_id, group_id, created_by) values (app_tenant(), sqlc.arg(id), sqlc.arg(idp_group_id), sqlc.arg(group_id)::uuid, sqlc.narg(created_by));

-- name: MappingScopeMembers :one
select coalesce(array_agg(distinct m::text), '{}')::text[] from (
	select member_id m from group_members where group_id = sqlc.arg(group_id)
	union select member_id from idp_group_members where idp_group_id = sqlc.arg(idp_group_id)) x;

-- name: MappingByID :one
select idp_group_id, group_id from idp_group_mappings where id = sqlc.arg(id);

-- name: DeleteMapping :exec
delete from idp_group_mappings where id = sqlc.arg(id);

-- name: GroupHasMapping :one
select exists (select 1 from idp_group_mappings where group_id = sqlc.arg(group_id)::uuid);

-- name: ReconcileCount :one
select count(*) from idp_reconcile(sqlc.arg(member_id)::uuid);

-- name: ReconcileChanges :many
select group_id::uuid as group_id, added::bool as added from idp_reconcile(sqlc.arg(member_id)::uuid);

-- name: IdPGroupIDByName :one
select id from idp_groups where lower(external_id) = lower(sqlc.arg(name)::text) or lower(display_name) = lower(sqlc.arg(name)::text)
order by (lower(external_id) = lower(sqlc.arg(name)::text)) desc, id limit 1;

-- name: GroupMappedTo :one
select exists (select 1 from idp_group_mappings where group_id = sqlc.arg(group_id)::uuid and idp_group_id = sqlc.arg(idp_group_id)::uuid);

-- name: ClearGroupUnit :exec
update groups set source_unit_id = null, source_unit_sub = false where id = sqlc.arg(id) and source_unit_id is not null;

-- name: MarkGroupsUnreadable :execrows
-- Una riga scritta solo la prima volta: da lì parte un avviso solo, finché i gruppi non tornano leggibili.
insert into tenant_idp_settings as s (tenant_id, groups_unreadable_at) values (app_tenant(), now())
on conflict (tenant_id) do update set groups_unreadable_at = now() where s.groups_unreadable_at is null;

-- name: ClearGroupsUnreadable :exec
update tenant_idp_settings set groups_unreadable_at = null where groups_unreadable_at is not null;

-- name: SaveGroupsTest :exec
insert into idp_group_tests (tenant_id, member_id, problem, result)
values (app_tenant(), sqlc.arg(member_id)::uuid, sqlc.arg(problem), sqlc.arg(result))
on conflict (tenant_id, member_id) do update set at = now(), problem = excluded.problem, result = excluded.result;

-- name: LastGroupsTest :one
select t.at, t.problem, t.result from idp_group_tests t where t.member_id = sqlc.arg(member_id)::uuid and t.at > now() - interval '1 hour';
