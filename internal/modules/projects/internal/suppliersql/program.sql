-- name: ProgramProjects :many
select x.element_id::text from ext_project x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
where x.program_id = $1 order by e.start_at nulls last, e.number;

-- name: ProjectManagers :many
-- mine: anche la persona indicata è project manager del progetto, da sola o con altri.
select distinct on (sh.element_id) sh.element_id::text as project_id, m.id::text as id, m.display_name, exists (select 1 from role_assignments o where o.tenant_id = sh.tenant_id and o.element_id = sh.element_id
  and o.role_id = sh.role_id and o.member_id = sqlc.narg(member_id)::uuid)::boolean as mine
from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
where sh.element_id = any(sqlc.arg(project_ids)::uuid[]) order by sh.element_id, sh.created_at;

-- name: Programs :many
select e.id::text from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'program'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and (sqlc.arg(include_closed)::bool or coalesce(o.category, '') not in ('done', 'cancelled')) order by e.title limit 200;

-- name: SetProgram :exec
insert into ext_project (tenant_id, element_id, program_id) values (app_tenant(), $1, $2)
on conflict (tenant_id, element_id) do update set program_id = excluded.program_id;
