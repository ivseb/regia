-- name: ApplicationCodeQuality :many
select q.project_key, r.name, q.gate_status, q.url, q.conditions, q.bugs, q.vulnerabilities, q.hotspots, q.code_smells, q.lines_of_code,
		  case when true then q.coverage::float8 end as coverage, case when true then q.duplications::float8 end as duplications, coalesce(q.security_rating, '')::text as security_rating, q.analysis_at
		from code_quality q
		join connector_repositories r on r.tenant_id = q.tenant_id and r.id = q.repository_id
		join integrations i on i.tenant_id = q.tenant_id and i.id = q.integration_id and i.active
		where r.application_element_id = $1 and r.mapping_status = 'confirmed' and r.missing_since is null
		order by lower(r.name), q.project_key;
