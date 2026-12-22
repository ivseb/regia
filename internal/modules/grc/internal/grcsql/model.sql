-- name: ActiveFrameworks :many
select f.id as framework_id, f.key, f.name, v.id as version_id, v.version from tenant_frameworks tf
join framework_versions v on v.id = tf.framework_version_id and v.status = 'published'
join frameworks f on f.id = v.framework_id
where tf.status = 'active' order by f.name;

-- name: VersionRequirements :many
select r.id, r.version_id, r.ref, r.title, r.kind, coalesce(r.body, '')::text as summary, coalesce(p.ref, '')::text as parent,
  (r.kind not in ('chapter','annex') and not exists (select 1 from requirements c where c.parent_id = r.id))::boolean as assessable
from requirements r left join requirements p on p.id = r.parent_id
where r.version_id = any(sqlc.arg(versions)::uuid[]) order by r.ordinal;

-- name: ModelControls :many
select e.id, e.ref, e.title, coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as phase_category,
  coalesce(x.owner_id::text, '')::text as owner_id, coalesce(mb.display_name, '')::text as owner, x.frequency, x.effectiveness, x.control_kind, x.automation,
  x.assessed_at, x.collectors
from ext_control x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join members mb on mb.tenant_id = x.tenant_id and mb.id = x.owner_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.number;

-- name: ControlRequirementPairs :many
select control_element_id, requirement_id, coverage from control_requirements;

-- name: ApplicabilityRows :many
select coalesce(a.requirement_id, a.control_element_id) as subject, a.scope_kind,
  coalesce(a.target_element_id, a.target_org_unit_id) as target, a.status, coalesce(a.rule_key, '')::text as rule,
  coalesce(a.justification, '')::text as justification, coalesce(mb.display_name, '')::text as decided_by, a.decided_at,
  coalesce(e.ref, ou.code, '')::text as target_key, coalesce(e.title, ou.name, '')::text as target_name
from applicability a
left join members mb on mb.tenant_id = a.tenant_id and mb.id = a.decided_by
left join elements e on e.tenant_id = a.tenant_id and e.id = a.target_element_id
left join spaces se on se.tenant_id = e.tenant_id and se.id = e.space_id
left join org_units ou on ou.tenant_id = a.tenant_id and ou.id = a.target_org_unit_id
where a.requirement_element_id is null and (e.id is null or e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))
order by a.rule_key nulls last;

-- name: ApplicationCriticalities :many
select a.element_id::text as element_id, coalesce(a.criticality, '')::text as criticality from ext_application a
join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: ControlEvidenceRows :many
select g.control_element_id, e.id, e.ref, e.title, x.kind, coalesce(x.collector, '')::text as collector, x.status,
  x.scope_kind, coalesce(x.target_element_id, x.target_org_unit_id) as target, x.valid_from, x.valid_until,
  coalesce(mb.display_name, '')::text as validated_by, x.validated_at, coalesce(x.signature, '')::text as signature,
  coalesce(te.ref, ou.code, '')::text as target_key, coalesce(te.title, ou.name, '')::text as target_name
from grc_evidence_controls g
join ext_evidence x on x.tenant_id = g.tenant_id and x.element_id = g.evidence_element_id
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join members mb on mb.tenant_id = x.tenant_id and mb.id = x.validated_by
left join elements te on te.tenant_id = x.tenant_id and te.id = x.target_element_id
left join spaces st on st.tenant_id = te.tenant_id and st.id = te.space_id
left join org_units ou on ou.tenant_id = x.tenant_id and ou.id = x.target_org_unit_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by x.valid_from desc;

-- name: VerifiedRequirementLinks :many
with links as (
  select l.requirement_element_id as rid, l.framework_key as fk, l.ref from grc_requirement_links l
  union
  select x.element_id, split_part(r.v, ':', 1), substr(r.v, strpos(r.v, ':') + 1)
  from ext_requirement x
  join requirement_catalogs c on c.tenant_id = x.tenant_id and c.key = x.catalog_key and c.version = x.catalog_version
  cross join lateral jsonb_array_elements(c.definition -> 'items') it
  cross join lateral jsonb_array_elements_text(coalesce(it -> 'regulatory', '[]'::jsonb)) r(v)
  where x.origin = 'catalog' and it ->> 'key' = x.catalog_item_key and strpos(r.v, ':') > 0
),
-- Prima le verifiche con la loro applicazione: unita a elements dopo, l'applicazione calcolata
-- con coalesce non fa da chiave di join e su molti elementi il planner li incrocia tutti.
verified as materialized (
  select c.requirement_element_id as rid, coalesce(imp.application_id, wp.application_id) as app,
    v.id, v.verified_at, v.verified_by, v.signature
  from applicability c
  join requirement_verifications v on v.tenant_id = c.tenant_id and v.id = c.last_verification_id and v.outcome = 'verified'
  left join ext_impact imp on imp.tenant_id = c.tenant_id and imp.element_id = c.target_element_id
  left join ext_work_package wp on wp.tenant_id = c.tenant_id and wp.element_id = c.target_element_id
  where c.status = 'applicable' and c.progress = 'verified' and c.last_verification_id is not null
)
select links.fk, links.ref, v.id, e.ref as key, e.title, v.app,
  coalesce(ae.ref, '')::text as app_key, coalesce(ae.title, '')::text as app_name, v.verified_at, coalesce(mb.display_name, '')::text as verified_by, v.signature
from links
join verified v on v.rid = links.rid
join elements e on e.id = links.rid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join elements ae on ae.tenant_id = e.tenant_id and ae.id = v.app
join spaces sa on sa.tenant_id = ae.tenant_id and sa.id = ae.space_id
left join members mb on mb.tenant_id = ae.tenant_id and mb.id = v.verified_by;
