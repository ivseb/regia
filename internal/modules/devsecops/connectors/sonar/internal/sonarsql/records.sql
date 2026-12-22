-- name: Qualities :many
select r.id as project_id, q.project_key, r.name, q.branch, q.gate_status, q.conditions, q.bugs, q.vulnerabilities, q.hotspots, q.code_smells,
  q.coverage, q.duplications, coalesce(q.reliability_rating, '') as reliability_rating, coalesce(q.security_rating, '') as security_rating,
  coalesce(q.maintainability_rating, '') as maintainability_rating, coalesce(q.security_review_rating, '') as security_review_rating,
  q.lines_of_code, q.analysis_at, q.read_at, q.url,
  i.name as integration_name, a.id as app_id, a.ref as app_key, a.title as app_name, coalesce(xa.code, '') as app_code
from code_quality q
join connector_repositories r on r.tenant_id = q.tenant_id and r.id = q.repository_id and r.mapping_status = 'confirmed'
join integrations i on i.tenant_id = q.tenant_id and i.id = q.integration_id and i.active
join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
where (sqlc.arg(application_id)::text = '' or r.application_element_id::text = sqlc.arg(application_id)::text)
  and (sqlc.arg(integration_id)::text = '' or q.integration_id::text = sqlc.arg(integration_id)::text)
order by case q.gate_status when 'error' then 0 when 'none' then 1 when 'warn' then 2 else 3 end, lower(r.name)
limit sqlc.arg(row_limit)::int;
