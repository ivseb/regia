-- name: IsActiveMember :one
select exists (select 1 from members where id::text = sqlc.arg(id)::text and status = 'active');

-- name: SeesConfidential :one
-- Falso solo quando l'elemento è riservato e la persona non è fra chi lo vede.
select (conf_can_see(confidential_root_id, sqlc.arg(member_id)::uuid) or conf_shared_ok(shared_read, sqlc.arg(member_id)::uuid))::boolean from elements where id = sqlc.arg(id);

-- name: SetAssignee :exec
update elements set assignee_id = sqlc.narg(assignee_id), version = version + 1, updated_by = sqlc.narg(updated_by) where id = sqlc.arg(id);

-- name: CurrentPlannedIn :one
select target_id from relations where source_id = sqlc.arg(source_id) and type_id = sqlc.arg(type_id) limit 1;

-- name: ClearPlannedIn :exec
delete from relations where source_id = sqlc.arg(source_id) and type_id = sqlc.arg(type_id);

-- name: PlanItem :exec
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(type_id), sqlc.arg(source_id), sqlc.arg(target_id), sqlc.narg(created_by));

-- name: ItemFacts :one
select case when true then (select display_name from members where id = sqlc.narg(assignee_id)) end as assignee,
       (select count(*) from elements c left join options o on o.tenant_id = c.tenant_id and o.id = c.state_id
         where c.parent_id = sqlc.arg(element_id)::uuid and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id)) and coalesce(o.category, '') <> 'cancelled')::int as children,
       (select count(*) from elements c left join options o on o.tenant_id = c.tenant_id and o.id = c.state_id
         where c.parent_id = sqlc.arg(element_id)::uuid and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id)) and coalesce(o.category, '') not in ('done', 'cancelled'))::int as open_children,
       case when true then (select e.ref from relations r
          join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
          join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.target_id
          join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
         where r.source_id = sqlc.arg(element_id)::uuid limit 1) end as sprint,
       coalesce((select sum(minutes) from work_logs where element_id = sqlc.arg(element_id)::uuid), 0)::bigint as minutes;

-- name: SprintFacts :one
select (select count(*) from elements e
          join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'sprint'
          join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'in_progress'
         where e.space_id = sqlc.arg(space_id) and e.id <> sqlc.arg(sprint_id) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))::int as active,
       (select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
         where r.target_id = sqlc.arg(sprint_id))::int as items,
       (select count(*) from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
          join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = r.tenant_id and e.id = r.source_id
          left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
         where r.target_id = sqlc.arg(sprint_id) and coalesce(o.category, '') not in ('done', 'cancelled'))::int as open_items;

-- name: MemberName :one
select display_name from members where id::text = sqlc.arg(id)::text;

-- name: ElementKeyTitle :one
select e.ref::text as key, e.title from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id::text = sqlc.arg(id)::text;
