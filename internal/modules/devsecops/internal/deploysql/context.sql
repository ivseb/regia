-- name: ContextRepositories :many
select r.full_name, r.html_url as url, r.description, r.default_branch, i.kind as provider, r.archived, r.private, r.service_name as service, r.last_synced_at
		from connector_repositories r join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id
		where r.application_element_id = $1 and r.mapping_status = 'confirmed' and r.missing_since is null
		union all select a.source, a.source, '', '', 'github', false, false, '', null
		from application_sources a where a.application_id = $1 and a.repository_id is null
		order by 6, 1;

-- name: ContextServices :many
select s.id::text as id, s.name, s.repository from application_release_services s where s.archived_at is null and s.application_element_id = $1 order by s.name;

-- name: ContextLastRelease :one
select r.id::text as id, sv.name as service, r.version, coalesce(en.name, '')::text as environment, coalesce(en.is_production, false)::boolean as production, r.released_at as at
			from releases r join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
			left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
			where sv.archived_at is null and sv.application_element_id = $1 order by r.released_at desc, r.id limit 1;
