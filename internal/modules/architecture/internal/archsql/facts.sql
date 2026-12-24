-- Gli archi «dependent dipende da dependency» tra le relazioni dei tipi dell'architettura,
-- secondo il verso di ogni tipo, sono ripetuti nelle query che li usano: sqlc non compone frammenti.

-- name: DependencyEdges :many
select (case when rt.impact_direction = 'reverse' then r.target_id else r.source_id end)::uuid as dependent,
       (case when rt.impact_direction = 'reverse' then r.source_id else r.target_id end)::uuid as dependency
from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
where rt.ea_category is not null and rt.impact_direction <> 'none';

-- name: VisibleApplicationIDs :many
select e.id from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'application'
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: SupportedCapabilities :many
-- Le capability supportate dall'applicazione e quelle che le contengono.
with recursive up(id) as (
		select r.target_id from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'supports'
		where r.source_id = $1
		union select e.parent_id from elements e join up on e.id = up.id where e.parent_id is not null
	)
select e.title, c.code from up join elements e on e.id = up.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join ext_capability c on c.tenant_id = e.tenant_id and c.element_id = e.id;

-- name: DirectDependencies :many
select distinct e.title, coalesce(a.code, c.code) as code
from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category is not null and rt.impact_direction <> 'none'
join elements e on e.id = case when rt.impact_direction = 'reverse' then r.source_id else r.target_id end
	and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join ext_capability c on c.tenant_id = e.tenant_id and c.element_id = e.id
where (r.source_id = sqlc.arg(id)::uuid or r.target_id = sqlc.arg(id)::uuid)
  and case when rt.impact_direction = 'reverse' then r.target_id else r.source_id end = sqlc.arg(id)::uuid;

-- name: ApplicationTimeAndSupportEnd :one
select a.time_rating, case when true then (select min(coalesce(least(t.end_of_support, t.end_of_life), t.end_of_support, t.end_of_life))
	from application_technologies at join technologies t on t.tenant_id = at.tenant_id and t.id = at.technology_id where at.application_id = a.element_id) end as support_end
from ext_application a where a.element_id = $1;

-- name: ImpactApplication :one
select application_id from scope_impacts where element_id = $1;

-- name: ImpactedApplications :many
select i.application_id from scope_impacts i
join elements e on e.tenant_id = i.tenant_id and e.id = i.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) where i.request_id = $1;
