-- name: CodeRefs :many
select lower(sv.name)::text as name, 'servizio'::text as label, e.id, e.ref, e.title, coalesce(a.code, '') as code
from services sv
join elements e on e.tenant_id = sv.tenant_id and e.id = sv.application_element_id and e.deleted_at is null and sv.archived_at is null
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
union all
select lower(x.n), 'repository', e.id, e.ref, e.title, coalesce(a.code, '')
from connector_repositories r
join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.kind in ('github', 'gitlab', 'gitea')
cross join lateral (values (r.name), (r.full_name), (replace(r.full_name, '/', '_'))) as x(n)
join elements e on e.tenant_id = r.tenant_id and e.id = r.application_element_id and e.deleted_at is null
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where r.mapping_status = 'confirmed';

-- name: CatalogApplications :many
select e.id, e.ref, e.title, coalesce(a.code, '') as code
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null;
