-- name: OpenDependencyUpdates :many
select u.service_id::text as service_id, lower(p->>'name')::text as package, u.ref, u.title, u.url, coalesce(p->>'to', '')::text as target
from dependency_updates u cross join lateral jsonb_array_elements(u.packages) p
where u.closed_at is null and u.service_id = any(sqlc.arg(service_ids)::uuid[]) and coalesce(p->>'name', '') <> ''
order by u.opened_at desc;

-- name: FindingAliases :one
select aliases from findings where id = sqlc.arg(id);

-- name: FindingEvents :many
select e.at, e.kind, e.from_stage, e.to_stage, e.note, m.display_name
from vuln_events e left join members m on m.tenant_id = e.tenant_id and m.id = e.actor_id
where e.finding_id = sqlc.arg(finding_id) order by e.at desc, e.id limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;

-- name: ExceptionCountsForDashboard :one
select count(*) filter (where x.status = 'approved' and x.until >= sqlc.arg(today)::date) as approved, count(*) filter (where x.status = 'pending') as pending
from vuln_exceptions x join elements xe on xe.tenant_id = x.tenant_id and xe.id = x.application_id
join spaces xs on xs.tenant_id = xe.tenant_id and xs.id = xe.space_id
where sqlc.narg(application)::text is null or (x.application_id::text = sqlc.narg(application)::text or xe.id = (select element_ref_id(sqlc.narg(application)::text)));

-- name: ApprovedExceptionsPerApplication :many
select application_id::text as application_id, count(*) as total from vuln_exceptions where status = 'approved' and until >= sqlc.arg(today)::date group by 1;

-- name: ActiveTeams :many
select id::text, name from org_units where kind = 'team' and not archived order by name;

-- name: ApplicationsWithFindings :many
-- Ogni applicazione che ha o ha avuto vulnerabilità: il menu vale anche per «In eccezione» e «Chiuse».
select ae.id::text as id, ae.ref, ae.title from elements ae
join spaces asp on asp.tenant_id = ae.tenant_id and asp.id = ae.space_id
where exists (select 1 from findings f where f.tenant_id = ae.tenant_id and f.application_element_id = ae.id
  and not exists (select 1 from services sa where sa.tenant_id = f.tenant_id and sa.id = f.service_id and sa.archived_at is not null))
order by lower(ae.title), ae.id;

-- name: ThirdPartyApplicationIDs :many
select element_id::text from ext_application where origin = 'third_party' and element_id::text = any(sqlc.arg(ids)::text[]);
