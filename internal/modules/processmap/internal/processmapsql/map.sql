-- name: PublishedProcesses :many
select p.key, p.name, et.key as type_key, et.name as type_name, p.applies_when, v.number, v.definition
from process_definitions p
join process_versions v on v.process_id = p.id and v.status = 'published'
join element_types et on et.id = p.type_id
where not p.archived order by et.name, p.priority, p.key;

-- name: ReviewTypes :many
select t.key, t.name, coalesce(rt.name, a.name, '')::text as team, t.scope, t.mandatory, t.archived
from review_types t left join org_units rt on rt.id = t.unit_id left join advice_areas a on a.key = t.area_key;

-- name: BodyNames :many
select id::text as id, name from governance_bodies;

-- name: ActivePolicies :many
select coalesce(t.key, '')::text as type_key, a.stage, a.rules from approval_policies a
left join element_types t on t.id = a.type_id where a.active and a.stage not like '@%' order by a.name;

-- name: ObjectRoleNames :many
select key, name from roles where 'object' = any(scopes);

-- name: UnpublishedProcesses :many
select p.key, p.name, et.name as type_name from process_definitions p join element_types et on et.id = p.type_id
where not p.archived and not exists (select 1 from process_versions v where v.process_id = p.id and v.status = 'published')
order by et.name, p.name;
