-- name: InsertAutomationLog :exec
insert into automation_log (tenant_id, process_id, version, rule_key, rule_name, event, element_id, occurrence, status, note, system, actor_id)
values (app_tenant(), sqlc.narg(process_id)::uuid, sqlc.narg(version)::int, @rule_key::text, @rule_name::text, left(@event::text, 200),
        @element_id::uuid, @occurrence::text, @status::text, @note::text, @system::bool, sqlc.narg(actor_id)::uuid);

-- name: AutomationRuns :many
select l.id, l.at, l.rule_key, l.rule_name, l.event, coalesce(p.key, '')::text as process_key, coalesce(p.name, '')::text as process_name,
       coalesce(l.version, 0)::int as version, coalesce(e.ref, '')::text as element_key, e.title as element_title, l.occurrence,
       l.status, l.note, l.system, coalesce(m.display_name, '')::text as actor
from automation_log l
join elements e on e.tenant_id = l.tenant_id and e.id = l.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join process_definitions p on p.tenant_id = l.tenant_id and p.id = l.process_id
left join members m on m.tenant_id = l.tenant_id and m.id = l.actor_id
where (@status::text = '' or l.status = @status::text)
  and (not @problems::bool or l.status <> 'applied')
  and (@process::text = '' or p.key = @process::text or p.id::text = @process::text)
  and (@days::int = 0 or l.at >= now() - make_interval(days => @days::int))
  and (@before::bigint = 0 or l.id < @before::bigint)
order by l.id desc limit @max_rows::int;
