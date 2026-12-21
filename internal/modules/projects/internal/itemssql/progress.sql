-- name: ScheduleItem :exec
update elements set start_at = $2, due_at = $3, version = version + 1, updated_by = $4 where id = $1;

-- name: SetProjectDates :exec
update elements p set start_at = w.s, due_at = w.e from (
    select min(e.start_at) s, max(e.due_at) e from elements e
    left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
    where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.start_at is not null and coalesce(o.category, '') <> 'cancelled'
      and e.id in (select element_id from ext_work_package where project_id = $1
                   union all select element_id from ext_plan_activity where project_id = $1
                   union all select element_id from ext_milestone where project_id = $1)) w
where p.id = $1 and w.s is not null;

-- name: RecordProgress :exec
insert into ext_plan_progress (tenant_id, element_id, recorded_on, percent, note, member_id)
values (app_tenant(), $1, $2, $3, $4, $5);

-- name: ActivityPercent :exec
update ext_plan_activity set percent = $2 where element_id = $1;

-- name: ProgressHistory :many
select p.id, to_char(p.recorded_on, 'YYYY-MM-DD') as recorded_on, p.percent::float8 as percent, p.note, m.display_name,
to_char(p.created_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') as created_at
from ext_plan_progress p left join members m on m.tenant_id = p.tenant_id and m.id = p.member_id
where p.element_id = $1 order by p.created_at desc limit 200;
