-- name: LatestEarnedValue :one
select s.cpi, s.spi, s.period_end
from ext_project p
join ev_snapshots s on s.tenant_id = p.tenant_id and s.element_id = p.element_id
where p.element_id = sqlc.arg(element_id)::uuid and p.ev_enabled and s.period_end <= sqlc.arg(as_of)
order by s.period_end desc limit 1;

-- name: LateReviews :many
select coalesce(e.ref, '')::text as ref, e.title, coalesce(u.name, a.name, '')::text as team, x.due_on, x.mandatory
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join review_types y on y.tenant_id = x.tenant_id and y.id = x.review_type_id
left join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id
left join advice_areas a on a.tenant_id = y.tenant_id and a.key = y.area_key
where x.request_id = sqlc.arg(request_id)::uuid and x.stage in ('submitted', 'exam') and x.due_on < sqlc.arg(as_of)
order by x.due_on, e.number;

-- name: BlockedImpacts :many
with imp as (
    select e.id, coalesce(e.ref, '') as key, ap.title as app
    from delivery_impacts x
    join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
    join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
    join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
    left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
    where x.request_id = sqlc.arg(request_id)::uuid and coalesce(o.category, '') not in ('done', 'cancelled')
)
select imp.key::text as key, imp.app::text as application, ('attende ' || coalesce(p.ref, '') || ', in ritardo dal ' || to_char(p.due_at, 'DD/MM/YYYY'))::text as reason
from imp
join relations rel on rel.source_id = imp.id
join relation_types rt on rt.tenant_id = rel.tenant_id and rt.id = rel.type_id and rt.key = 'depends_on'
join elements p on p.tenant_id = rel.tenant_id and p.id = rel.target_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
left join options po on po.tenant_id = p.tenant_id and po.id = p.state_id
where coalesce(po.category, '') not in ('done', 'cancelled') and p.due_at < sqlc.arg(as_of)
union all
select imp.key, imp.app, ('valutazione ' || coalesce(u.name, a.name, '') || ' in ritardo (scadeva il ' || to_char(x.due_on, 'DD/MM/YYYY') || ')')::text
from imp join ext_review x on x.impact_id = imp.id
join review_types y on y.tenant_id = x.tenant_id and y.id = x.review_type_id
left join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id
left join advice_areas a on a.tenant_id = y.tenant_id and a.key = y.area_key
where x.mandatory and x.stage in ('submitted', 'exam') and x.due_on < sqlc.arg(as_of)
union all
select imp.key, imp.app, ('esito negativo della valutazione ' || coalesce(u.name, a.name, ''))::text
from imp join ext_review x on x.impact_id = imp.id
join review_types y on y.tenant_id = x.tenant_id and y.id = x.review_type_id
left join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id
left join advice_areas a on a.tenant_id = y.tenant_id and a.key = y.area_key
where x.stage = 'concluded' and x.outcome_polarity = 'negative' and x.superseded_by is null
order by 1, 3;

-- name: RequestDoneLines :many
select ('- ' || coalesce(e.ref, '') || ' ' || ap.title || ': ' || coalesce(o.name, ''))::text as line
from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.request_id = sqlc.arg(request_id)::uuid and o.category = 'done' and e.resolved_at >= sqlc.arg(from_at) and e.resolved_at < sqlc.arg(to_at)
union all
select ('- passaggio a «' || (a.added->>'name') || '» il ' || to_char(a.created_at, 'DD/MM/YYYY'))::text
from activities a where a.element_id = sqlc.arg(request_id)::uuid and a.kind = 'state' and a.created_at >= sqlc.arg(from_at) and a.created_at < sqlc.arg(to_at);

-- name: RequestNextLines :many
select ('- ' || coalesce(e.ref, '') || ' ' || ap.title
       || case when e.start_at > sqlc.arg(from_at) then ': inizio il ' || to_char(e.start_at, 'DD/MM/YYYY')
               else ': fine prevista il ' || to_char(e.due_at, 'DD/MM/YYYY') end)::text as line
from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.request_id = sqlc.arg(request_id)::uuid and coalesce(o.category, '') not in ('done', 'cancelled')
  and ((e.start_at > sqlc.arg(from_at) and e.start_at <= sqlc.arg(to_at)) or (e.due_at > sqlc.arg(from_at) and e.due_at <= sqlc.arg(to_at)))
order by coalesce(e.start_at, e.due_at), e.number;
