-- name: ModelApplications :many
-- Applicazioni in vita (non dismesse).
select e.id, e.ref::text as ref, e.title, a.owner_team_id, t.name as team_name, a.rto_minutes, a.rpo_minutes, a.supports_critical_function
from elements e join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id and et.key = sqlc.arg(type_key)::text
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
order by e.title;

-- name: ModelCapabilities :many
-- Capability non dismesse.
select e.id, e.ref::text as ref, e.title, c.code, e.parent_id
from elements e join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id and et.key = sqlc.arg(type_key)::text
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join ext_capability c on c.tenant_id = e.tenant_id and c.element_id = e.id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and coalesce(o.category, '') <> 'done'
order by coalesce(c.position, 0), e.title;

-- name: ModelRelations :many
-- Coppie origine → destinazione di un tipo di relazione (supports, provided_by).
select r.source_id, r.target_id from relations r
join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation_key)::text;

-- name: ModelDependencyEdges :many
-- Archi «dependent dipende da dependency» fra applicazioni, secondo il verso del tipo di relazione
-- (come l'analisi d'impatto dell'architettura).
select distinct case when rt.impact_direction = 'reverse' then r.target_id else r.source_id end::uuid as dependent,
       case when rt.impact_direction = 'reverse' then r.source_id else r.target_id end::uuid as dependency
from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
where rt.ea_category = 'dependency' and rt.impact_direction <> 'none';

-- name: ModelProviders :many
-- Fornitori collegati e impegno peggiore fra i contratti attivi.
select p.id, p.ref::text as ref, p.title,
  case when true then (select max(c.rto_minutes) from ict_contracts c where c.provider_element_id = p.id and (c.end_date is null or c.end_date >= sqlc.arg(today)::date)) end as rto_minutes,
  case when true then (select max(c.rpo_minutes) from ict_contracts c where c.provider_element_id = p.id and (c.end_date is null or c.end_date >= sqlc.arg(today)::date)) end as rpo_minutes
from elements p join element_types et on et.tenant_id = p.tenant_id and et.id = p.type_id and et.key = sqlc.arg(type_key)::text
join spaces s on s.tenant_id = p.tenant_id and s.id = p.space_id
where p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) and not p.is_draft;

-- name: ModelBIAs :many
-- BIA con l'ultima versione approvata.
select e.id, e.ref::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category, x.capability_id,
  x.critical, x.mtpd_minutes, x.rto_minutes, x.rpo_minutes, e.created_at,
  case when true then v.version end as approved_version,
  case when true then v.approved_at end as approved_at,
  case when true then (select m.display_name from members m where m.tenant_id = v.tenant_id and m.id = v.approved_by) end as approved_by,
  case when true then v.critical end as approved_critical,
  case when true then v.mtpd_minutes end as approved_mtpd,
  case when true then v.rto_minutes end as approved_rto,
  case when true then v.rpo_minutes end as approved_rpo
from ext_bia x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join lateral (select * from bia_versions bv where bv.tenant_id = x.tenant_id and bv.bia_id = x.element_id order by bv.version desc limit 1) v on true
where coalesce(o.category, '') <> 'cancelled'
order by e.created_at;

-- name: ModelPlans :many
-- Piani di continuità.
select pg.id, pg.ref::text as ref, pg.title, r.target_id, kp.approved_version
from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = sqlc.arg(relation_key)::text
join elements pg on pg.tenant_id = r.tenant_id and pg.id = r.source_id and pg.deleted_at is null and (pg.confidential_root_id is null or conf_viewer_ok(pg.confidential_root_id))
join spaces s on s.tenant_id = pg.tenant_id and s.id = pg.space_id
left join kb_pages kp on kp.tenant_id = pg.tenant_id and kp.element_id = pg.id
order by pg.title;

-- name: ModelTests :many
-- Test di resilienza, dal più recente.
select e.id, e.ref::text as ref, e.title, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category, x.test_type, x.subject_id,
  x.planned_on, x.executed_on, x.outcome, x.rto_measured_minutes, x.rpo_measured_minutes
from ext_resilience_test x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
order by coalesce(x.executed_on, x.planned_on) desc nulls last, e.created_at desc;
