-- name: ApplicationTimeRating :one
select time_rating from ext_application where element_id = $1;

-- name: SetApplicationTime :exec
update ext_application set time_rating = nullif(sqlc.arg(rating)::text, ''), time_note = sqlc.arg(note),
	time_rated_at = case when nullif(sqlc.arg(rating)::text, '') is distinct from time_rating then now() else time_rated_at end
where element_id = sqlc.arg(element_id);

-- name: ListTechnologies :many
select t.id, t.name, t.version, t.vendor, t.category, t.end_of_support, t.end_of_life, t.notes,
	(select count(*) from application_technologies a where a.technology_id = t.id) as applications
from technologies t order by lower(t.name), t.version;

-- name: InsertTechnology :exec
insert into technologies (tenant_id, id, name, version, vendor, category, end_of_support, end_of_life, notes)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name), coalesce(sqlc.narg(version)::text, ''), coalesce(sqlc.narg(vendor)::text, ''),
	coalesce(sqlc.narg(category)::text, ''), sqlc.narg(end_of_support)::date, sqlc.narg(end_of_life)::date, coalesce(sqlc.narg(notes)::text, ''));

-- name: UpdateTechnology :execrows
update technologies set name = coalesce(sqlc.narg(name)::text, name), version = coalesce(sqlc.narg(version)::text, version), vendor = coalesce(sqlc.narg(vendor)::text, vendor),
	category = coalesce(sqlc.narg(category)::text, category), end_of_support = case when sqlc.arg(set_end_of_support)::boolean then sqlc.narg(end_of_support)::date else end_of_support end,
	end_of_life = case when sqlc.arg(set_end_of_life)::boolean then sqlc.narg(end_of_life)::date else end_of_life end, notes = coalesce(sqlc.narg(notes)::text, notes), updated_at = now()
where id = sqlc.arg(id);

-- name: DeleteTechnology :one
delete from technologies where id = $1 returning trim(name || ' ' || version)::text as name;

-- name: ReleaseApplicationTechnologies :exec
delete from application_technologies where application_id = sqlc.arg(application_id) and not technology_id = any(sqlc.arg(ids)::uuid[]);

-- name: AttachApplicationTechnologies :exec
insert into application_technologies (tenant_id, application_id, technology_id)
select app_tenant(), sqlc.arg(application_id), t.id from technologies t where t.id = any(sqlc.arg(ids)::uuid[]) on conflict do nothing;

-- name: CountTechnologies :one
select count(*) from technologies where id = any(sqlc.arg(ids)::uuid[]);

-- name: RationalizationApplications :many
select e.id, e.ref::text as ref, e.title, a.code, t.name as team, a.criticality, a.supports_critical_function,
	a.time_rating, a.time_note, coalesce(o.name, '')::text as state, (coalesce(o.category, '') = 'done')::boolean as retired,
	exists (select 1 from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'supports' where r.source_id = e.id) as has_capability
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.title;

-- name: TechnologiesNearEndOfSupport :many
select at.application_id, t.id, trim(t.name || ' ' || t.version)::text as technology, t.end_of_support, t.end_of_life
from application_technologies at join technologies t on t.tenant_id = at.tenant_id and t.id = at.technology_id
where coalesce(least(t.end_of_support, t.end_of_life), t.end_of_support, t.end_of_life) <= current_date + sqlc.arg(warning_days)::int;

-- name: ApplicationTimeNote :one
select time_note::text from ext_application where element_id = $1;

-- name: ApplicationTechnologies :many
select t.id, t.name, t.version, t.end_of_support, t.end_of_life from application_technologies at
join technologies t on t.tenant_id = at.tenant_id and t.id = at.technology_id where at.application_id = $1 order by lower(t.name);
