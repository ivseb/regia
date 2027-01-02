-- Le due letture delle applicazioni hanno lo stesso elenco di colonne e di join: sqlc non compone frammenti.

-- name: ApplicationsPage :many
select e.id, e.ref::text as ref, e.title, e.body_text::text as body_text, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       a.code, a.criticality, a.supports_critical_function, a.data_classification, a.hosting, a.rto_minutes, a.rpo_minutes,
       a.owner_team_id, t.name as team,
       coalesce((select array_agg(ae.title order by ae.title) from relations r
                 join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('composed_of', 'uses')
                 join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.source_id and ae.deleted_at is null and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
                 where r.target_id = e.id), '{}')::text[] as assets, a.origin, je.ref as joined_into, je.title as joined_into_title
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join elements je on je.tenant_id = a.tenant_id and je.id = a.joined_into and je.deleted_at is null and (je.confidential_root_id is null or conf_viewer_ok(je.confidential_root_id))
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
and (sqlc.arg(q)::text = '' or e.title ilike '%' || sqlc.arg(q)::text || '%' or a.code ilike sqlc.arg(q)::text || '%' or (e.ref) ilike sqlc.arg(q)::text
     or sqlc.arg(details)::bool and (e.body_text ilike '%' || sqlc.arg(q)::text || '%' or t.name ilike '%' || sqlc.arg(q)::text || '%'))
and (cardinality(sqlc.arg(ids)::text[]) = 0 or e.id::text = any(sqlc.arg(ids)::text[]))
order by e.title, e.id limit nullif(sqlc.arg(row_limit)::int, 0) offset sqlc.arg(row_offset)::bigint;

-- name: ApplicationByID :many
select e.id, e.ref::text as ref, e.title, e.body_text::text as body_text, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       a.code, a.criticality, a.supports_critical_function, a.data_classification, a.hosting, a.rto_minutes, a.rpo_minutes,
       a.owner_team_id, t.name as team,
       coalesce((select array_agg(ae.title order by ae.title) from relations r
                 join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('composed_of', 'uses')
                 join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.source_id and ae.deleted_at is null and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
                 where r.target_id = e.id), '{}')::text[] as assets, a.origin, je.ref as joined_into, je.title as joined_into_title
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join elements je on je.tenant_id = a.tenant_id and je.id = a.joined_into and je.deleted_at is null and (je.confidential_root_id is null or conf_viewer_ok(je.confidential_root_id))
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
and e.id = $1;

-- name: InsertApplication :exec
insert into ext_application (tenant_id, element_id) values (app_tenant(), $1);

-- name: WriteApplication :exec
update ext_application set
	code = case when sqlc.arg(set_code)::boolean then sqlc.narg(code)::text else code end,
	criticality = case when sqlc.arg(set_criticality)::boolean then sqlc.narg(criticality)::text else criticality end,
	supports_critical_function = coalesce(sqlc.narg(critical_function)::boolean, supports_critical_function),
	data_classification = case when sqlc.arg(set_data)::boolean then sqlc.narg(data_classification)::text else data_classification end,
	hosting = case when sqlc.arg(set_hosting)::boolean then sqlc.narg(hosting)::text else hosting end,
	rto_minutes = case when sqlc.arg(clear_rto)::boolean then null else coalesce(sqlc.narg(rto_minutes)::int, rto_minutes) end,
	rpo_minutes = case when sqlc.arg(clear_rpo)::boolean then null else coalesce(sqlc.narg(rpo_minutes)::int, rpo_minutes) end,
	owner_team_id = case when sqlc.arg(set_team)::boolean then sqlc.narg(team_id)::uuid else owner_team_id end,
	origin = coalesce(sqlc.narg(origin)::text, origin)
where element_id = sqlc.arg(element_id);

-- name: ApplicationsByIDs :many
select e.id, e.ref::text as ref, e.title, e.body_text::text as body_text, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
       a.code, a.criticality, a.supports_critical_function, a.data_classification, a.hosting, a.rto_minutes, a.rpo_minutes,
       a.owner_team_id, t.name as team,
       coalesce((select array_agg(ae.title order by ae.title) from relations r
                 join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('composed_of', 'uses')
                 join elements ae on ae.tenant_id = r.tenant_id and ae.id = r.source_id and ae.deleted_at is null and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
                 where r.target_id = e.id), '{}')::text[] as assets, a.origin, je.ref as joined_into, je.title as joined_into_title
from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join elements je on je.tenant_id = a.tenant_id and je.id = a.joined_into and je.deleted_at is null and (je.confidential_root_id is null or conf_viewer_ok(je.confidential_root_id))
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
and e.id = any(sqlc.arg(ids)::uuid[]);
