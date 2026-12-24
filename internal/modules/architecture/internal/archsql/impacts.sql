-- Le due letture degli impatti hanno lo stesso elenco di colonne e di join: sqlc non compone frammenti.

-- name: ImpactByElement :many
select e.id, e.ref::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       x.request_id, r.ref::text as request_key, r.title as request_title,
       x.application_id, ap.ref::text as application_key, ap.title as application, a.criticality, coalesce(a.supports_critical_function, false)::boolean as critical_function,
       x.team_id, t.name as team, x.change_kind, x.technical_note, x.estimate_effort_days as effort_days, x.estimate_cost_cents as cost_cents,
       coalesce((select array_agg(d.ref order by d.number) from relations rel
                 join relation_types rt on rt.tenant_id = rel.tenant_id and rt.id = rel.type_id and rt.key = 'depends_on'
                 join elements d on d.tenant_id = rel.tenant_id and d.id = rel.target_id and d.deleted_at is null and (d.confidential_root_id is null or conf_viewer_ok(d.confidential_root_id))
                 join spaces ds on ds.tenant_id = d.tenant_id and ds.id = d.space_id
                 where rel.source_id = e.id), '{}')::text[] as depends_on,
       case when true then impact_priority(e.id) end as priority
from ext_impact x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements r on (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id)) and r.tenant_id = x.tenant_id and r.id = x.request_id
join spaces rs on rs.tenant_id = r.tenant_id and rs.id = r.space_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
left join ext_application a on a.tenant_id = ap.tenant_id and a.element_id = ap.id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where x.element_id = $1;

-- name: ImpactsOfRequest :many
select e.id, e.ref::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       x.request_id, r.ref::text as request_key, r.title as request_title,
       x.application_id, ap.ref::text as application_key, ap.title as application, a.criticality, coalesce(a.supports_critical_function, false)::boolean as critical_function,
       x.team_id, t.name as team, x.change_kind, x.technical_note, x.estimate_effort_days as effort_days, x.estimate_cost_cents as cost_cents,
       coalesce((select array_agg(d.ref order by d.number) from relations rel
                 join relation_types rt on rt.tenant_id = rel.tenant_id and rt.id = rel.type_id and rt.key = 'depends_on'
                 join elements d on d.tenant_id = rel.tenant_id and d.id = rel.target_id and d.deleted_at is null and (d.confidential_root_id is null or conf_viewer_ok(d.confidential_root_id))
                 join spaces ds on ds.tenant_id = d.tenant_id and ds.id = d.space_id
                 where rel.source_id = e.id), '{}')::text[] as depends_on,
       case when true then impact_priority(e.id) end as priority
from ext_impact x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements r on (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id)) and r.tenant_id = x.tenant_id and r.id = x.request_id
join spaces rs on rs.tenant_id = r.tenant_id and rs.id = r.space_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
left join ext_application a on a.tenant_id = ap.tenant_id and a.element_id = ap.id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where x.request_id = $1 order by impact_priority(e.id) nulls last, e.number;

-- name: CitedAssets :many
select a.id, a.ref::text as ref, a.title from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'concerns'
join elements a on a.tenant_id = r.tenant_id and a.id = r.target_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
join spaces s on s.tenant_id = a.tenant_id and s.id = a.space_id
where r.source_id = $1 order by a.title;

-- name: ProposedApplications :many
select distinct on (ap.id) ap.id, ap.ref::text as ref, ap.title, asset.title as via, rt2.key as relation, t.name as team
from relations c
join relation_types rt on rt.tenant_id = c.tenant_id and rt.id = c.type_id and rt.key = 'concerns'
join elements asset on (asset.confidential_root_id is null or conf_viewer_ok(asset.confidential_root_id)) and asset.tenant_id = c.tenant_id and asset.id = c.target_id
join relations comp on comp.tenant_id = c.tenant_id and comp.source_id = asset.id
join relation_types rt2 on rt2.tenant_id = comp.tenant_id and rt2.id = comp.type_id and rt2.key in ('composed_of', 'uses')
join elements ap on ap.tenant_id = comp.tenant_id and ap.id = comp.target_id and ap.deleted_at is null and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id))
join spaces s on s.tenant_id = ap.tenant_id and s.id = ap.space_id
left join ext_application a on a.tenant_id = ap.tenant_id and a.element_id = ap.id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where c.source_id = sqlc.arg(request_id)
  and not exists (select 1 from ext_impact x where x.request_id = sqlc.arg(request_id) and x.application_id = ap.id)
order by ap.id, rt2.key;

-- name: ImpactExists :one
select exists (select 1 from ext_impact x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
where x.request_id = $1 and x.application_id = $2 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)));

-- name: InsertImpact :exec
insert into ext_impact (tenant_id, element_id, request_id, application_id, team_id, change_kind,
	technical_note, estimate_effort_days, estimate_cost_cents, priority_order)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(request_id), sqlc.arg(application_id), sqlc.narg(team_id)::uuid, sqlc.arg(change_kind),
	sqlc.arg(technical_note), sqlc.narg(effort_days), sqlc.narg(cost_cents), sqlc.narg(priority_order)::int);

-- name: TeamManager :one
select manager_id from org_units where id = $1;

-- name: RequestImpactByRef :one
select e.id from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join delivery_impacts x on x.tenant_id = e.tenant_id and x.element_id = e.id
where (e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text))) and x.request_id = sqlc.arg(request_id) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: DependencyWouldCycle :one
with recursive ancestors(id) as (
	select sqlc.arg(dependency_id)::uuid union
	select r.target_id from ancestors a join relations r on r.source_id = a.id
	join relation_types rt on rt.id = r.type_id and rt.tenant_id = r.tenant_id and rt.key = 'depends_on'
	join delivery_impacts i on i.element_id = r.target_id and i.tenant_id = r.tenant_id and i.request_id = sqlc.arg(request_id)::uuid
) select exists(select 1 from ancestors where id = sqlc.arg(impact_id)::uuid);

-- name: ImpactHasDependents :one
select exists(select 1 from relations r
	join relation_types rt on rt.id = r.type_id and rt.tenant_id = r.tenant_id and rt.key = 'depends_on'
	join delivery_impacts x on x.element_id = r.source_id and x.tenant_id = r.tenant_id
	where r.target_id = sqlc.arg(impact_id) and x.request_id = sqlc.arg(request_id));

-- name: UpdateImpact :exec
update ext_impact set
	team_id = case when sqlc.arg(set_team)::boolean then sqlc.narg(team_id)::uuid else team_id end,
	change_kind = coalesce(sqlc.narg(change_kind)::text, change_kind),
	technical_note = coalesce(sqlc.narg(technical_note)::text, technical_note),
	estimate_effort_days = case when 'estimate_effort_days' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(effort_days), estimate_effort_days) end,
	estimate_cost_cents = case when 'estimate_cost_cents' = any(sqlc.arg(clear)::text[]) then null else coalesce(sqlc.narg(cost_cents), estimate_cost_cents) end
where element_id = sqlc.arg(element_id);

-- name: ElementIsScheduled :one
select (start_at is not null or due_at is not null)::boolean from elements where id = $1;

-- name: ClearElementSchedule :exec
update elements set start_at = null, due_at = null where id = $1;

-- name: RefreshRequestSchedule :exec
update elements set (start_at, due_at) = (select min(e.start_at), max(e.due_at)
	from delivery_impacts i join elements e on e.id = i.element_id and e.tenant_id = i.tenant_id
	where i.request_id = $1) where id = $1;

-- name: DeleteDependsOn :exec
delete from relations r using relation_types rt where rt.tenant_id = r.tenant_id and rt.id = r.type_id
	and rt.key = 'depends_on' and r.source_id = $1;

-- name: BumpElementVersion :exec
update elements set version = version + 1, updated_by = sqlc.narg(member_id)::uuid where id = sqlc.arg(id);

-- name: CitedAssetTitles :many
select a.title from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'concerns'
join elements a on a.tenant_id = r.tenant_id and a.id = r.target_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
where r.source_id = $1;

-- name: RequestImpactSummary :one
select coalesce(array_agg(distinct ap.title) filter (where ap.title is not null), '{}')::text[] as applications,
       coalesce(array_agg(distinct t.name) filter (where t.name is not null), '{}')::text[] as teams,
       coalesce(array_agg(distinct a.data_classification) filter (where a.data_classification is not null), '{}')::text[] as classes,
       case when true then (array_agg(a.criticality order by case a.criticality when 'critical' then 4 when 'high' then 3 when 'medium' then 2 when 'low' then 1 else 0 end desc)
          filter (where a.criticality is not null))[1] end as criticality,
       coalesce(bool_or(a.supports_critical_function), false)::boolean as critical,
       count(*) as total,
       count(*) filter (where x.change_kind <> 'verify' and (x.estimate_effort_days is null or x.change_kind = 'pending') and coalesce(o.category, '') not in ('done', 'cancelled')) as to_estimate
from ext_impact x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join ext_application a on a.tenant_id = ap.tenant_id and a.element_id = ap.id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where x.request_id = $1 and x.change_kind <> 'none' and coalesce(o.category, '') <> 'cancelled';

-- name: ApplicationDataClassification :one
select data_classification from ext_application where element_id = $1;
