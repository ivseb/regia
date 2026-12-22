-- name: LateRemediationSteps :one
select count(*) from vuln_remediation_steps st join vuln_exceptions x on x.tenant_id = st.tenant_id and x.id = st.exception_id
		where x.application_id = sqlc.arg(application_id) and x.status = 'approved' and not st.done and st.due < sqlc.arg(today)::date;

-- name: ApplicationPipelineServices :many
select id::text as id, (first_seen_at is not null)::boolean as on_pipeline from application_release_services where archived_at is null and application_element_id = $1;

-- name: RequestReleaseFacts :one
select count(distinct r.id) as total, count(distinct r.id) filter (where exists (select 1 from release_arrivals ra
			join environments e on e.tenant_id = ra.tenant_id and e.id = ra.environment_id and e.is_production where ra.release_id = r.id)) as production,
		case when true then max(r.released_at) end as last_release,
		coalesce(array_agg(distinct c.number) filter (where c.number is not null), '{}')::text[] as changes,
		coalesce(array_agg(distinct sv.name) filter (where sv.name is not null), '{}')::text[] as services
		from changes c
		left join release_changes rc on rc.tenant_id = c.tenant_id and rc.change_id = c.id
		left join releases r on r.tenant_id = rc.tenant_id and r.id = rc.release_id and r.service_id in (select id from application_release_services)
		left join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
		where c.request_element_id = $1;
