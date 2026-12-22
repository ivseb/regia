-- Gli archi «dependent dipende da dependency» tra le relazioni dei tipi dell'architettura,
-- secondo il verso di ogni tipo, sono ripetuti nelle query che li usano: sqlc non compone frammenti.

-- name: AppDependents :one
-- Conta le applicazioni che dipendono da una (a tutti i livelli e dirette): «union» scarta le righe già viste e i cicli terminano.
with recursive edges as materialized (
	select case when rt.impact_direction = 'reverse' then r.target_id else r.source_id end as dependent,
	       case when rt.impact_direction = 'reverse' then r.source_id else r.target_id end as dependency
	from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
	where rt.ea_category is not null and rt.impact_direction <> 'none'),
	d(id, lvl) as (
		select dependent, 1 from edges where dependency = sqlc.arg(id)::uuid
		union
		select e.dependent, 2 from edges e join d on e.dependency = d.id
	)
select count(distinct x.id) as total, count(distinct x.id) filter (where exists (select 1 from edges where dependency = sqlc.arg(id)::uuid and dependent = x.id)) as direct
from d join elements x on x.id = d.id and x.deleted_at is null and (x.confidential_root_id is null or conf_viewer_ok(x.confidential_root_id))
join element_types t on t.tenant_id = x.tenant_id and t.id = x.type_id and t.key = 'application'
where d.id <> sqlc.arg(id)::uuid;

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
with edges as (
	select case when rt.impact_direction = 'reverse' then r.target_id else r.source_id end as dependent,
	       case when rt.impact_direction = 'reverse' then r.source_id else r.target_id end as dependency
	from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
	where rt.ea_category is not null and rt.impact_direction <> 'none')
select distinct e.title, coalesce(a.code, c.code) as code from edges
join elements e on e.id = edges.dependency and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join ext_capability c on c.tenant_id = e.tenant_id and c.element_id = e.id
where edges.dependent = sqlc.arg(id)::uuid;

-- name: ApplicationTimeAndSupportEnd :one
select a.time_rating, case when true then (select min(coalesce(least(t.end_of_support, t.end_of_life), t.end_of_support, t.end_of_life))
	from application_technologies at join technologies t on t.tenant_id = at.tenant_id and t.id = at.technology_id where at.application_id = a.element_id) end as support_end
from ext_application a where a.element_id = $1;

-- name: ImpactApplication :one
select application_id from scope_impacts where element_id = $1;

-- name: ImpactedApplications :many
select i.application_id from scope_impacts i
join elements e on e.tenant_id = i.tenant_id and e.id = i.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) where i.request_id = $1;
