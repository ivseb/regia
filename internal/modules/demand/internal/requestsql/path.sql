-- name: ListPathImpacts :many
select e.id, e.ref::text as key, e.title, coalesce(ap.title, '') as application, coalesce(t.name, '') as team,
       coalesce(o.name, '') as state, coalesce(o.category, '') as state_category
from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
where (sqlc.arg(is_request)::boolean and x.request_id = sqlc.arg(element_id) and coalesce(o.category, '') <> 'cancelled')
   or (not sqlc.arg(is_request)::boolean and x.element_id = sqlc.arg(element_id))
order by case when sqlc.arg(is_request)::boolean then impact_priority(x.element_id) end nulls last, e.number;

-- name: ListAwaitedImpacts :many
select e.id, e.ref::text as key, coalesce(ap.title, '') as application, coalesce(t.name, '') as team,
    coalesce(ref.id::text, tl.id::text, '')::text as member_id, coalesce(ref.display_name, tl.display_name, '') as who,
    exists (select 1 from notifications n where n.element_id = e.id and n.kind = sqlc.arg(nudge_kind) and n.payload->>'event' = sqlc.arg(nudge_event)::text
        and n.created_at > now() - make_interval(secs => sqlc.arg(nudge_again_secs)::float8)) as nudged
from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
    and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join elements ap on ap.tenant_id = x.tenant_id and ap.id = x.application_id
    and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id))
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
left join members tl on tl.tenant_id = t.tenant_id and tl.id = t.manager_id and tl.status = 'active'
left join lateral (select m.id, m.display_name from role_assignments sh
    join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'team_lead'
    join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id and m.status = 'active'
    where sh.element_id = e.id order by sh.created_at limit 1) ref on true
where x.request_id = sqlc.arg(request_id) and x.estimate_effort_days is null and coalesce(o.category, '') not in ('done', 'cancelled')
order by e.number;
