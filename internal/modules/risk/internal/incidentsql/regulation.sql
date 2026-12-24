-- name: MatrixName :one
select name from risk_matrices where key = sqlc.arg(key);

-- name: DoraApplies :one
select coalesce((select dora_applies from tenant_regulations where tenant_id = app_tenant()),
	exists (select 1 from incident_schemes where key = 'dora' and active))::bool;

-- name: DoraChosen :one
select exists (select 1 from tenant_regulations where tenant_id = app_tenant() and dora_applies);

-- name: SetDoraApplies :exec
insert into tenant_regulations (tenant_id, dora_applies, updated_by) values (app_tenant(), sqlc.arg(dora), sqlc.narg(updated_by))
on conflict (tenant_id) do update set dora_applies = excluded.dora_applies, updated_by = excluded.updated_by, updated_at = now();

-- name: SetDoraScheme :exec
update incident_schemes set active = sqlc.arg(dora)::bool, updated_at = now() where key = 'dora' and active <> sqlc.arg(dora)::bool;

-- name: HasOwnRegisterItems :one
select (exists (
	select 1 from elements e
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key in ('risk', 'incident')
	where e.deleted_at is null and not e.is_draft
	  and (e.reporter_id = sqlc.arg(member_id) or e.assignee_id = sqlc.arg(member_id) or e.created_by = sqlc.arg(member_id)
	       or exists (select 1 from role_assignments sh where sh.element_id = e.id
	                  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)))))
	or exists (
	select 1 from role_assignments sh
	join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'project_manager'
	join elements pj on pj.tenant_id = sh.tenant_id and pj.id = sh.element_id and pj.deleted_at is null
	join element_types pt on pt.tenant_id = pj.tenant_id and pt.id = pj.type_id and pt.key = 'project'
	join relations rel on rel.tenant_id = pj.tenant_id
	     and (pj.id in (rel.source_id, rel.target_id)
	          or exists (select 1 from project_requests pr where pr.tenant_id = pj.tenant_id and pr.project_id = pj.id
	                     and pr.request_id in (rel.source_id, rel.target_id)))
	join elements k on k.tenant_id = rel.tenant_id and k.id in (rel.source_id, rel.target_id) and k.deleted_at is null and not k.is_draft
	join element_types kt on kt.tenant_id = k.tenant_id and kt.id = k.type_id and kt.key = 'risk'
	where assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id))))::bool;

-- name: IncidentsOnApplication :many
select e.id::text as id, e.ref::text as key, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category, x.detected_at, x.is_major as major
from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(impacts)
join ext_incident x on x.tenant_id = r.tenant_id and x.element_id = r.source_id
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where r.target_id = sqlc.arg(application_id) order by x.detected_at desc limit 40;
