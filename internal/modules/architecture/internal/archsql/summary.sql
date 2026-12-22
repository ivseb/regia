-- name: ApplicationsImpactedBy :many
select distinct a.id, a.ref::text as ref
from scope_impacts x
join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
join elements a on a.tenant_id = x.tenant_id and a.id = x.application_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
join spaces sp on sp.tenant_id = a.tenant_id and sp.id = a.space_id
where x.request_id = $1 and coalesce(io.category, '') <> 'cancelled'
order by 2 limit 12;

-- name: IsJoined :one
select coalesce((select joined_into is not null from ext_application where element_id = $1), false)::boolean;

-- name: ApplicationOrigin :one
select coalesce((select origin from ext_application where element_id = $1), 'internal')::text;

-- name: OpenImpactsOfApplication :many
select ie.id, ie.ref::text as ref, ie.title, coalesce(io.name, '')::text as state, coalesce(io.category, '')::text as state_category,
rq.ref::text as request_key, rq.title as request_title, coalesce(ro.name, '')::text as request_state, coalesce(ro.category, '')::text as request_category
from scope_impacts x
join elements ie on ie.tenant_id = x.tenant_id and ie.id = x.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and not ie.is_draft
join spaces isp on isp.tenant_id = ie.tenant_id and isp.id = ie.space_id
left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
join elements rq on rq.tenant_id = x.tenant_id and rq.id = x.request_id and rq.deleted_at is null and (rq.confidential_root_id is null or conf_viewer_ok(rq.confidential_root_id))
join spaces rs on rs.tenant_id = rq.tenant_id and rs.id = rq.space_id
left join options ro on ro.tenant_id = rq.tenant_id and ro.id = rq.state_id
where x.application_id = $1 and coalesce(io.category, '') not in ('done', 'cancelled') and coalesce(ro.category, '') not in ('done', 'cancelled')
order by ie.created_at desc limit 40;
