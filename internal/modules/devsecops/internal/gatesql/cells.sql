-- name: DeployedChange :one
select coalesce(c.number, (select c2.number from release_changes rc
			join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id where rc.release_id = d.release_id limit 1), '')
from application_deployments_live d
join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
left join changes c on c.tenant_id = d.tenant_id and c.id = d.change_id
where lower(d.version) = lower(sqlc.arg(version)::text) and lower(e.name) = lower(sqlc.arg(env)::text)
  and (d.application_element_id::text = sqlc.arg(app_id)::text or d.service_id::text = any(sqlc.arg(service_ids)::text[]))
order by (d.change_id is null), d.started_at desc limit 1;

-- name: PlannedSeed :one
select p.version, coalesce(ch.number, '')::text as number, coalesce(to_char(p.planned_for, 'YYYY-MM-DD'), '')::text as planned_for
from release_plans p
left join application_release_services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id
left join changes ch on ch.tenant_id = p.tenant_id and ch.id = p.change_id
where p.status = 'planned' and (p.service_id is null or sv.id is not null) and (p.application_id::text = sqlc.arg(app_id)::text or sv.application_element_id::text = sqlc.arg(app_id)::text)
  and (p.environment is null or lower(p.environment) = lower(sqlc.arg(env)::text))
order by p.planned_for nulls last, p.created_at limit 1;

-- name: DeployedSeed :one
select d.version, coalesce(c.number, (select c2.number from release_changes rc
			join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id where rc.release_id = d.release_id limit 1), '')
from application_deployments_live d
join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
left join changes c on c.tenant_id = d.tenant_id and c.id = d.change_id
where d.application_element_id::text = sqlc.arg(app_id)::text and lower(e.name) = lower(sqlc.arg(env)::text) and d.status = 'succeeded'
order by d.started_at desc limit 1;

-- name: LastDecisionSeed :one
select coalesce(r.ref, ''), coalesce(d.version, ''), coalesce(d.change_number, '') from gate_decisions d
left join elements r on r.tenant_id = d.tenant_id and r.id = d.request_element_id
where d.application_element_id::text = sqlc.arg(app_id)::text and lower(d.environment) = lower(sqlc.arg(env)::text)
  and (d.version is not null or d.change_number is not null or d.request_element_id is not null)
order by d.created_at desc limit 1;

-- name: ChangeSeeds :many
select x.app::text as app, x.env::text as env, x.version::text as version, x.source::text as source, x.planned::text as planned from (
		select coalesce(p.application_id, sv.application_element_id)::text as app, coalesce(lower(p.environment), '') as env, p.version as version,
		       'planned' as source, coalesce(to_char(p.planned_for, 'YYYY-MM-DD'), '') as planned, 1 as ord
		from release_plans p left join application_release_services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id
		where p.status = 'planned' and (p.service_id is null or sv.id is not null) and p.change_id::text = sqlc.arg(change_id)::text
		union all
		select d.application_element_id::text, lower(e.name), d.version, 'deployed', '', 2
		from application_deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.change_id::text = sqlc.arg(change_id)::text
		union all
		select sv.application_element_id::text, lower(e.name), r.version, 'deployed', '', 3
		from release_changes rc join releases r on r.tenant_id = rc.tenant_id and r.id = rc.release_id
		join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
		join environments e on e.tenant_id = r.tenant_id and e.id = r.environment_id
		where rc.change_id::text = sqlc.arg(change_id)::text
	) x where x.app is not null order by ord, env, version, app, planned limit 61;

-- name: PendingOverrideExists :one
select exists (select 1 from gate_overrides where application_element_id::text = sqlc.arg(app_id)::text and environment = sqlc.arg(env) and status = 'pending');

-- name: ElementTypeKeyByRef :one
select t.key from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id where e.id = element_ref_id(sqlc.arg(ref)::text);

-- name: ElementTypeKeyByRefNoSpace :one
select t.key from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id where e.id = element_ref_id(sqlc.arg(ref)::text);
