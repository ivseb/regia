-- name: ManualItems :many
select e.id, coalesce(e.ref, '') as ref, e.title, t.key as type_key, t.name as type_name, coalesce(o.name, '') as state, coalesce(o.category, '') as state_category,
  mi.id as link_id, m.display_name as added_by, mi.added_at, mi.reason, (mi.plan_id is not null)::bool as planned, mi.baseline
from release_manual_items mi
join elements e on e.tenant_id = mi.tenant_id and e.id = mi.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members m on m.tenant_id = mi.tenant_id and m.id = mi.added_by
where mi.removed_at is null
  and ((sqlc.arg(release_id)::text <> '' and (mi.release_id::text = sqlc.arg(release_id)::text or mi.plan_id in (select p.id from release_plans p where p.release_id::text = sqlc.arg(release_id)::text)))
       or (sqlc.arg(plan_id)::text <> '' and mi.plan_id::text = sqlc.arg(plan_id)::text))
order by mi.added_at, e.id;

-- name: LockPlan :exec
select id from release_plans where id = $1 for update;

-- name: LockPlanOfItem :exec
select id from release_plans where id = (select plan_id from release_manual_items where id = sqlc.arg(item_id)::uuid) for update;

-- name: ManualItemDuplicate :one
select exists (select 1 from release_manual_items mi where mi.removed_at is null and mi.element_id = sqlc.arg(element_id)
  and ((sqlc.arg(release_id)::text <> '' and (mi.release_id::text = sqlc.arg(release_id)::text or mi.plan_id in (select p.id from release_plans p where p.release_id::text = sqlc.arg(release_id)::text)))
       or (sqlc.arg(plan_id)::text <> '' and mi.plan_id::text = sqlc.arg(plan_id)::text)));

-- name: InsertManualItem :exec
insert into release_manual_items (tenant_id, id, release_id, plan_id, element_id, reason, added_by)
values (app_tenant(), sqlc.arg(id), sqlc.narg(release_id), sqlc.narg(plan_id), sqlc.arg(element_id), sqlc.arg(reason), sqlc.narg(added_by));

-- name: ReleaseExists :one
select exists (select 1 from releases where id = $1);

-- name: PlanTarget :one
select status, release_id from release_plans where id = $1;

-- name: RemoveManualItem :one
update release_manual_items set removed_by = sqlc.narg(removed_by), removed_at = now(), removed_reason = sqlc.arg(reason)
where id = sqlc.arg(id) and removed_at is null returning release_id, plan_id, element_id;
