-- name: ByAdminSeen :one
select exists(select 1 from activities where element_id = @element_id::uuid and kind = 'by_admin'
    and field_key = @action::text and actor_id = sqlc.narg(actor_id)::uuid);

-- name: GroupActiveMembers :many
select gm.member_id::text from group_effective_members(@group_id::uuid) gm(member_id)
join members m on m.id = gm.member_id and m.status = 'active';

-- name: GroupWho :one
select g.name, coalesce((select array_agg(m.display_name order by m.display_name)
    from group_effective_members(g.id) gm(member_id) join members m on m.id = gm.member_id and m.status = 'active'), '{}')::text[] as people
from groups g where g.id = @group_id::uuid;

-- name: RoleHolders :many
select m.id::text as id, m.display_name as name from unnest(@roles::text[]) k(key)
join roles ro on ro.key = k.key
cross join lateral role_signer_level(@element_id::uuid, ro.key) lv
cross join lateral signer_holders(@element_id::uuid, ro.id, lv.level, lv.unit_id) h(member_id)
join members m on m.id = h.member_id
group by m.id, m.display_name order by m.display_name;

-- name: InsertAdminReview :exec
insert into admin_reviews(tenant_id, actor, action, element_id, reason)
values (app_tenant(), @actor::uuid, @action::text, sqlc.narg(element_id)::uuid, @reason::text);

-- name: AdminReviewers :many
select distinct m.id::text from members m join role_assignments ra on ra.tenant_id = m.tenant_id
    and ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
    and assignment_active(ra.valid_from, ra.expires_at) and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where m.status = 'active' and m.id <> @actor::uuid and r.permissions && array['*', 'tenant.admin'];
