-- name: RelationBetween :one
select id from relations where type_id = $1 and source_id = $2 and target_id = $3;

-- name: ExportTechnologies :many
select t.name, t.version, t.vendor, t.category, coalesce(to_char(t.end_of_support, 'YYYY-MM-DD'), '')::text as end_of_support,
	coalesce(to_char(t.end_of_life, 'YYYY-MM-DD'), '')::text as end_of_life,
	coalesce((select array_agg(coalesce(a.code, e.ref) order by e.title) from application_technologies at
	  join elements e on e.tenant_id = at.tenant_id and e.id = at.application_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	  join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	  join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
	  where at.technology_id = t.id), '{}')::text[] as applications
from technologies t order by lower(t.name), t.version;

-- name: ExportTimeRatings :many
select coalesce(a.code, e.ref)::text as application, a.time_rating::text as time_rating, a.time_note::text as time_note from ext_application a
join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where a.time_rating is not null order by e.title;

-- name: TechnologyByNameVersion :one
select id from technologies where lower(name) = lower(sqlc.arg(name)::text) and lower(version) = lower(sqlc.arg(version)::text);

-- name: LinkApplicationTechnology :exec
insert into application_technologies (tenant_id, application_id, technology_id)
values (app_tenant(), $1, $2) on conflict do nothing;
