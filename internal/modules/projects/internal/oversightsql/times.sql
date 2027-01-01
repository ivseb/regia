-- name: AnsweredReviews :many
-- Le valutazioni dei progetti a cui un team ha risposto nel periodo.
select coalesce(u.name, aa.name, '')::text as team, rt.key as type_key, rt.sla_days, x.submitted_at, x.decided_at, x.due_on, x.paused_days
from ext_review x
join elements p on p.tenant_id = x.tenant_id and p.id = x.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
left join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
where x.stage = 'concluded' and x.submitted_at is not null and x.decided_at >= @since::pg_catalog.timestamptz;

-- name: CompiledReviews :many
-- I questionari dei progetti inviati nel periodo, da quando sono stati aperti.
select rt.key as type_key, rt.compile_days, e.created_at, x.submitted_at, x.compile_due_on
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
join elements p on p.tenant_id = x.tenant_id and p.id = x.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
where x.submitted_at >= @since::pg_catalog.timestamptz;

-- name: TimedProjects :many
-- I progetti aperti e quelli che nel periodo hanno cambiato fase, anche se ora sono chiusi.
select e.id, e.title, e.created_at, e.process_version_id, coalesce(o.name, '')::text as state,
  (coalesce(o.category, '') not in ('done', 'cancelled'))::boolean as open
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = @type_key::text
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and not e.is_draft and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and (coalesce(o.category, '') not in ('done', 'cancelled')
    or exists (select 1 from activities a where a.element_id = e.id and a.kind = 'state' and a.created_at >= @since::pg_catalog.timestamptz));
