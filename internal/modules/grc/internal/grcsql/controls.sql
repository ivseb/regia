-- name: InsertControl :exec
insert into ext_control (tenant_id, element_id, owner_id, frequency, control_kind, automation, collectors)
values (app_tenant(), sqlc.arg(element_id), sqlc.narg(owner_id), sqlc.arg(frequency), sqlc.arg(control_kind), sqlc.arg(automation), sqlc.arg(collectors));

-- name: LockControl :one
select owner_id, frequency, control_kind, automation, collectors from ext_control where element_id = sqlc.arg(element_id) for update;

-- name: UpdateControlFields :exec
update ext_control set owner_id = sqlc.narg(owner_id), frequency = sqlc.arg(frequency), control_kind = sqlc.arg(control_kind),
  automation = sqlc.arg(automation), collectors = sqlc.arg(collectors)
where element_id = sqlc.arg(element_id);

-- name: ClearControlOwnerRole :exec
delete from role_assignments where element_id = sqlc.arg(element_id) and role_id = (select id from roles where key = sqlc.arg(role_key));

-- name: LockControlEffectiveness :one
select effectiveness from ext_control where element_id = sqlc.arg(element_id) for update;

-- name: AssessControl :exec
update ext_control set effectiveness = sqlc.arg(effectiveness), effectiveness_note = sqlc.arg(note), assessed_by = sqlc.narg(assessed_by),
  assessed_at = sqlc.arg(assessed_at)
where element_id = sqlc.arg(element_id);

-- name: DeletePublishedControlMappings :exec
delete from control_requirements cr using requirements r, framework_versions v
where cr.control_element_id = sqlc.arg(control_id) and r.id = cr.requirement_id and v.id = r.version_id and v.status = 'published';

-- name: InsertControlMapping :exec
insert into control_requirements (tenant_id, control_element_id, requirement_id, coverage, note)
values (app_tenant(), sqlc.arg(control_id), sqlc.arg(requirement_id), sqlc.arg(coverage), sqlc.narg(note));

-- name: ControlDetailRow :one
select x.owner_id, x.effectiveness_note, coalesce(m.display_name, '')::text as assessed_by, x.collectors, e.body_text
from ext_control x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.assessed_by where x.element_id = sqlc.arg(element_id);

-- name: ControlMappedRequirements :many
select r.id, f.key as framework_key, f.name as framework_name, r.ref, r.title, cr.coverage, coalesce(cr.note, '')::text as note,
  (v.status = 'published')::boolean as current,
  exists (select 1 from tenant_frameworks tf where tf.framework_version_id = v.id and tf.status = 'active') as enabled
from control_requirements cr join requirements r on r.id = cr.requirement_id
join framework_versions v on v.id = r.version_id join frameworks f on f.id = v.framework_id
where cr.control_element_id = sqlc.arg(control_id) order by f.key, r.ordinal;

-- name: ControlFactsRow :one
select coalesce(m.display_name, '')::text as owner, x.frequency, x.effectiveness,
  (select count(*) from control_requirements cr join requirements r on r.id = cr.requirement_id
     join framework_versions v on v.id = r.version_id and v.status = 'published' where cr.control_element_id = x.element_id)::bigint as requirements,
  coalesce((select array_agg(distinct f.key) from control_requirements cr join requirements r on r.id = cr.requirement_id
     join framework_versions v on v.id = r.version_id and v.status = 'published' join frameworks f on f.id = v.framework_id
     where cr.control_element_id = x.element_id), '{}')::text[] as frameworks,
  (select count(*) from grc_evidence_controls g join ext_evidence ev on ev.element_id = g.evidence_element_id
     where g.control_element_id = x.element_id and ev.status = 'valid' and ev.valid_from <= now() and (ev.valid_until is null or ev.valid_until > now()))::bigint as valid_evidence,
  (select count(*) from grc_evidence_controls g join ext_evidence ev on ev.element_id = g.evidence_element_id
     where g.control_element_id = x.element_id and ev.status = 'valid' and ev.valid_until > now()
     and ev.valid_until < now() + make_interval(days => coalesce((select expiry_notice_days from grc_settings), 30)))::bigint as expiring_evidence
from ext_control x left join members m on m.tenant_id = x.tenant_id and m.id = x.owner_id where x.element_id = sqlc.arg(element_id);

-- name: ApplicationRegulations :many
select distinct fw.key from applicability a join requirements r on r.id = a.requirement_id
join framework_versions v on v.id = r.version_id and v.status = 'published' join frameworks fw on fw.id = v.framework_id
join tenant_frameworks tf on tf.framework_version_id = v.id and tf.status = 'active'
where a.target_element_id = sqlc.arg(element_id) and a.scope_kind = 'application' and a.status <> 'not_applicable' order by 1;

-- name: ControlTexts :many
select x.element_id::text as element_id, e.body_text from ext_control x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id;

-- name: PublishedControlMappings :many
select (f.key || ':' || r.ref)::text as ref, cr.coverage, coalesce(cr.note, '')::text as note
from control_requirements cr join requirements r on r.id = cr.requirement_id
join framework_versions v on v.id = r.version_id and v.status = 'published' join frameworks f on f.id = v.framework_id
where cr.control_element_id = sqlc.arg(control_id) order by f.key, r.ordinal;
