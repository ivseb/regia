-- name: SprintsOf :many
select e.id, e.ref::text as key, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as category,
       case when e.start_at is null then null else to_char(e.start_at at time zone 'UTC', 'YYYY-MM-DD') end as start,
       case when e.due_at is null then null else to_char(e.due_at at time zone 'UTC', 'YYYY-MM-DD') end as "end"
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'sprint'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.space_id = sqlc.arg(space_id) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and (sqlc.arg(all_sprints)::boolean or coalesce(o.category, '') in ('todo', 'in_progress'))
order by case o.category when 'in_progress' then 0 when 'todo' then 1 else 2 end,
         case when o.category in ('done', 'cancelled') then null else e.start_at end nulls last,
         e.start_at desc nulls last, e.number;

-- name: NextSprintNumber :one
select (count(*) + 1)::int from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'sprint'
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.space_id = sqlc.arg(space_id);

-- name: InsertSprintGoal :exec
insert into ext_sprint (tenant_id, element_id, goal) values (app_tenant(), sqlc.arg(element_id), sqlc.arg(goal)::text);

-- name: SetSprintDates :exec
update elements set start_at = sqlc.narg(start_at), due_at = sqlc.narg(due_at) where id = sqlc.arg(id);

-- name: UpdateSprintDates :exec
update elements set start_at = sqlc.narg(start_at), due_at = sqlc.narg(due_at), version = version + 1 where id = sqlc.arg(id);

-- name: SetTitle :exec
update elements set title = sqlc.arg(title)::text, version = version + 1, updated_by = sqlc.narg(updated_by) where id = sqlc.arg(id);

-- name: UpsertSprintGoal :exec
insert into ext_sprint (tenant_id, element_id, goal) values (app_tenant(), sqlc.arg(element_id), sqlc.arg(goal)::text)
on conflict (tenant_id, element_id) do update set goal = excluded.goal;

-- name: OpenSprintItems :many
select e.id from relations r
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where r.target_id = sqlc.arg(sprint_id) and r.type_id = sqlc.arg(type_id) and coalesce(o.category, '') not in ('done', 'cancelled');

-- name: SprintTotals :many
-- Voci e punti di ogni sprint, interi: non seguono il filtro dell'elenco, perché la chiusura sposta tutte le voci aperte.
select pl.sprint_id::text as sprint_id, count(*)::int as items,
       count(*) filter (where pl.category = 'done')::int as items_done,
       count(*) filter (where pl.category not in ('done', 'cancelled'))::int as items_open,
       coalesce(sum(pl.points), 0)::float8 as points,
       coalesce(sum(pl.points) filter (where pl.category = 'done'), 0)::float8 as points_done
from (select r.target_id as sprint_id, coalesce(o.category, '') as category,
             case when jsonb_typeof(e.fields->(sqlc.arg(points_field)::text)) = 'number' then (e.fields->>(sqlc.arg(points_field)::text))::float8 end as points
      from relations r
      join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and not e.is_draft
        and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
      left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
      where r.target_id = any(sqlc.arg(sprint_ids)::uuid[]) and r.type_id = sqlc.arg(type_id)) pl
group by pl.sprint_id;

-- name: CarryOverItems :many
select e.id from relations r
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where r.target_id = sqlc.arg(sprint_id) and r.type_id = sqlc.arg(type_id) and coalesce(o.category, '') not in ('done', 'cancelled')
order by e.rank collate "C" nulls last;

-- name: NextPlannedSprint :one
select e.id, e.ref::text as key from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'sprint'
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'todo'
where e.space_id = sqlc.arg(space_id) and e.id <> sqlc.arg(sprint_id) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by e.start_at nulls last, e.number limit 1;

-- name: RememberCarriedOver :exec
insert into ext_sprint (tenant_id, element_id, carried_over) values (app_tenant(), sqlc.arg(element_id), sqlc.arg(carried_over)::uuid[])
on conflict (tenant_id, element_id) do update set carried_over = (select array(select distinct unnest(ext_sprint.carried_over || excluded.carried_over)));

-- name: ReopenSprintClock :execrows
update ext_sprint set closed_at = null where element_id = sqlc.arg(element_id) and closed_at is not null and started_at is not null;

-- name: SprintCommitment :one
select coalesce(sum(case when jsonb_typeof(e.fields->'punti') = 'number' then (e.fields->>'punti')::float8 end), 0)::float8 as points,
       count(*)::int as items
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
join elements e on e.tenant_id = r.tenant_id and e.id = r.source_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where r.target_id = sqlc.arg(sprint_id) and coalesce(o.category, '') <> 'cancelled';

-- name: StartSprintClock :exec
insert into ext_sprint (tenant_id, element_id, started_at, committed, committed_unit)
values (app_tenant(), sqlc.arg(element_id), now(), sqlc.arg(committed), sqlc.arg(committed_unit)::text)
on conflict (tenant_id, element_id) do update set started_at = coalesce(ext_sprint.started_at, now()),
  committed = excluded.committed, committed_unit = excluded.committed_unit;

-- name: StopSprintClock :exec
insert into ext_sprint (tenant_id, element_id, closed_at) values (app_tenant(), sqlc.arg(element_id), now())
on conflict (tenant_id, element_id) do update set closed_at = now();

-- name: SprintGoal :one
select goal from ext_sprint where element_id = sqlc.arg(element_id);

-- name: EmptyEpics :many
select e.ref::text as key, e.title, coalesce(o.name, '')::text as state
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'epic'
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.space_id = sqlc.arg(space_id) and e.deleted_at is null and e.resolved_at is null and not e.is_draft
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and not exists (select 1 from elements c where c.tenant_id = e.tenant_id and c.parent_id = e.id and c.deleted_at is null)
order by e.created_at desc limit 50;
