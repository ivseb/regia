-- name: SamplePopulation :many
select ev.element_id::text from grc_evidence_controls gc
join ext_evidence ev on ev.tenant_id = gc.tenant_id and ev.element_id = gc.evidence_element_id
where gc.control_element_id = sqlc.arg(control_id) and ev.status in ('valid','revoked')
  and ev.valid_from::date <= sqlc.arg(period_to) and (ev.valid_until is null or ev.valid_until::date >= sqlc.arg(period_from))
  and (cardinality(sqlc.arg(apps)::uuid[]) = 0 or ev.scope_kind <> 'application' or ev.target_element_id = any(sqlc.arg(apps)::uuid[]))
order by ev.element_id;

-- name: InsertSample :one
insert into grc_audit_samples (tenant_id, engagement_id, control_element_id, seed, size, population, drawn_by)
values (app_tenant(), sqlc.arg(engagement_id), sqlc.arg(control_id), sqlc.arg(seed), sqlc.arg(size), sqlc.arg(population), sqlc.narg(drawn_by))
returning id::text;

-- name: InsertSampleItem :exec
insert into grc_audit_sample_items (tenant_id, sample_id, position, evidence_element_id)
values (app_tenant(), sqlc.arg(sample_id), sqlc.arg(position), sqlc.arg(evidence_id));

-- name: SampleHeader :one
select sa.id::text as id, sa.engagement_id::text as engagement_id, c.id::text as control_id, c.ref, c.title, sa.seed, sa.size, sa.population,
  coalesce(m.display_name, '')::text as drawn_by, sa.drawn_at, g.period_from, g.period_to
from grc_audit_samples sa join grc_audit_engagements g on g.tenant_id = sa.tenant_id and g.id = sa.engagement_id
join elements c on c.tenant_id = sa.tenant_id and c.id = sa.control_element_id
join spaces sp on sp.tenant_id = c.tenant_id and sp.id = c.space_id
left join members m on m.tenant_id = sa.tenant_id and m.id = sa.drawn_by where sa.id = sqlc.arg(id);

-- name: SampleItems :many
select si.position, e.id::text as id, e.ref, e.title, ev.kind, ev.status, ev.valid_from::date as valid_from, case when true then ev.valid_until::date end as valid_until,
  coalesce(ev.url, '')::text as url, si.outcome, si.note, coalesce(m.display_name, '')::text as assessed_by, si.assessed_at
from grc_audit_sample_items si join elements e on e.tenant_id = si.tenant_id and e.id = si.evidence_element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join ext_evidence ev on ev.tenant_id = e.tenant_id and ev.element_id = e.id
left join members m on m.tenant_id = si.tenant_id and m.id = si.assessed_by
where si.sample_id = sqlc.arg(sample_id) order by si.position;

-- name: SampleEngagementID :one
select engagement_id::text from grc_audit_samples where id = sqlc.arg(id);

-- name: AssessSampleItem :execrows
update grc_audit_sample_items set outcome = sqlc.arg(outcome), note = sqlc.arg(note), assessed_by = sqlc.narg(assessed_by), assessed_at = now()
where sample_id = sqlc.arg(sample_id) and position = sqlc.arg(position);

-- name: ControlSampleIDs :many
select id::text from grc_audit_samples where control_element_id = sqlc.arg(control_id) order by drawn_at desc;

-- name: EngagementSampleIDs :many
select id::text from grc_audit_samples where engagement_id = sqlc.arg(engagement_id) order by drawn_at;
