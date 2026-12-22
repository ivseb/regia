-- name: GetSandboxLink :one
select role, linked_tenant_id::text as linked_tenant_id, with_sample, created_at, refreshed_at, baseline from sandbox_links;

-- name: ListMemberPermissions :many
select distinct unnest(r.permissions)::text as permission from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)::uuid);

-- name: GetTenantLocale :one
select locale from tenant_language;

-- name: GetBaseCurrency :one
select base_currency from tenants where id = sqlc.arg(id)::uuid;

-- name: DeleteTenant :exec
delete from tenants where id = sqlc.arg(id)::uuid;

-- name: InsertMainLink :exec
insert into sandbox_links (tenant_id, role, linked_tenant_id, with_sample, created_by)
values (app_tenant(), 'main', sqlc.arg(linked_tenant_id)::uuid, sqlc.arg(with_sample)::bool, sqlc.arg(created_by)::uuid);

-- name: InsertSandboxLink :exec
insert into sandbox_links (tenant_id, role, linked_tenant_id, with_sample, created_by, baseline)
values (app_tenant(), 'sandbox', sqlc.arg(linked_tenant_id)::uuid, sqlc.arg(with_sample)::bool, sqlc.arg(created_by)::uuid, sqlc.arg(baseline)::jsonb);

-- name: RefreshBaseline :exec
update sandbox_links set baseline = sqlc.arg(baseline)::jsonb, refreshed_at = now();

-- name: TouchRefreshed :exec
update sandbox_links set refreshed_at = now();

-- name: SetBaseline :exec
update sandbox_links set baseline = sqlc.arg(baseline)::jsonb;

-- name: InsertPromotion :exec
insert into sandbox_promotions (tenant_id, sandbox_tenant_id, promoted_by, items, summary)
values (app_tenant(), sqlc.arg(sandbox_tenant_id)::uuid, sqlc.arg(promoted_by)::uuid, sqlc.arg(items)::jsonb, sqlc.arg(summary)::jsonb);

-- name: ListPromotions :many
select h.id::text as id, h.promoted_at, coalesce(m.display_name, '')::text as promoted_by, h.items, h.summary
from sandbox_promotions h left join members m on m.tenant_id = h.tenant_id and m.id = h.promoted_by
order by h.promoted_at desc limit 50;
