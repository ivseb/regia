-- name: FleetApplications :many
select e.id, e.ref::text as ref, e.title, a.code, coalesce(a.criticality, '')::text as criticality, a.supports_critical_function,
	coalesce(a.data_classification, '')::text as data_classification, coalesce(e.fields ->> sqlc.arg(exposure_field)::text, '')::text as exposure
from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(a.lifecycle, '') <> 'retired'
	and (sqlc.narg(applications)::uuid[] is null or e.id = any(sqlc.narg(applications)::uuid[]))
order by e.title;

-- Conta solo l'ultimo check_run del branch predefinito del repository (quello del connettore, associato al servizio per
-- nome o per repository). Se il branch non è noto, solo i check_run dello stesso commit di un rilascio del servizio: una
-- pipeline di una pull request o di un branch di lavoro non cambia lo stato del servizio. Più workflow sullo stesso
-- commit (esecuzioni diverse) si sommano: i test in uno, l'immagine in un altro.
-- name: FleetServices :many
select s.id, s.name, s.repository, s.application_element_id,
	case when cr.at is null then null else cr.at end as checked_at, case when cr.commit is null then null else cr.commit end as commit,
	coalesce((select jsonb_agg(x order by c2.at) from check_runs c2, jsonb_array_elements(c2.checks) x
	          where c2.service_id = s.id and c2.commit = cr.commit and coalesce(c2.ref, '') = coalesce(cr.ref, '')), cr.checks)::jsonb as checks
from services s
left join lateral (select r.default_branch from connector_repositories r
                   where r.mapping_status = 'confirmed' and (lower(r.service_name) = lower(s.name) or lower(r.full_name) = lower(coalesce(s.repository, '')))
                   order by r.last_synced_at desc nulls last limit 1) db on true
left join lateral (select c.at, c.commit, c.ref, c.checks from check_runs c
                   where c.service_id = s.id
                     and (case when db.default_branch is not null
                               then regexp_replace(coalesce(c.ref, ''), '^refs/heads/', '') = db.default_branch
                               else exists (select 1 from releases rl where rl.service_id = c.service_id and rl.commit = c.commit) end)
                   order by c.at desc limit 1) cr on true
where s.archived_at is null and (sqlc.narg(applications)::uuid[] is null or s.application_element_id = any(sqlc.narg(applications)::uuid[]))
order by s.name;

-- Per asset: le applicazioni che l'asset compone o usa.
-- name: AssetApplications :many
select e.id, e.ref::text as ref, e.title,
	coalesce(array_agg(r.target_id::text) filter (where r.target_id is not null), '{}')::text[] as applications
from elements e join ext_logical_asset x on x.tenant_id = e.tenant_id and x.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join relation_types rt on rt.tenant_id = e.tenant_id and rt.key in (sqlc.arg(composed_of)::text, sqlc.arg(uses)::text)
left join relations r on r.tenant_id = e.tenant_id and r.source_id = e.id and r.type_id = rt.id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) group by 1, 2, 3 order by e.title;

-- name: ImpactReviewApplications :many
select e.ref::text as ref, e.title, coalesce(t.name, '')::text as team, coalesce(t.id::text, '')::text as team_id, count(p.id) as plans
from elements e join ext_application a on a.element_id = e.id left join org_units t on t.id = a.owner_team_id
left join release_plans p on p.application_id = e.id and p.status = 'planned'
where e.id = any(sqlc.arg(applications)::uuid[]) group by e.id, e.ref, e.title, t.name, t.id order by count(p.id) desc, e.title, e.id;

-- name: AdherenceReleaseSbomCounts :one
select (select count(*) from releases where service_id = any(sqlc.arg(services)::uuid[])) as releases, (select count(*) from sboms where service_id = any(sqlc.arg(services)::uuid[])) as sboms;
