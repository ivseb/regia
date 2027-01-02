-- Riga di una valutazione con i dati del tipo e del team: le tre query hanno lo stesso elenco di colonne
-- (e quindi lo stesso tipo di riga, convertibile dall'una all'altra).

-- name: ReviewByID :one
select e.id, e.ref, e.title, rt.id as type_id, rt.key as type_key, rt.name as type_name, rt.scope, coalesce(x.unit_id::text, '')::text as unit_id, coalesce(t.name, aa.name, '')::text as team, t.manager_id as lead_id,
       rt.sla_days, rt.deciders, rt.outcomes, x.template_id, coalesce(x.request_id, x.project_id) as request_id, coalesce(x.impact_id, x.work_package_id) as impact_id,
       x.mandatory, x.stage, x.answers,
       x.submitted_at, x.due_on, x.compile_due_on, x.paused_on, x.outcome, x.outcome_label, x.outcome_polarity, x.decision_note, x.decided_at,
       x.decided_by, x.superseded_by, x.opened_by_rule, x.required_missing, rt.escalation_days, rt.reminder_days, rt.compile_days,
       x.reminded_at, x.overdue_notified_at, x.escalated_at, coalesce(o.category, '') as element_state_cat, coalesce(o.name, '') as element_state, e.created_at as element_created_at,
       e.version as element_version, e.process_version_id as element_process_ver,
       (select se.ref from elements se join spaces ss on ss.tenant_id = se.tenant_id and ss.id = se.space_id where (se.confidential_root_id is null or conf_viewer_ok(se.confidential_root_id)) and se.id = x.superseded_by) as superseded_by_key,
       dm.display_name as decided_by_name, (x.project_id is not null)::bool as on_project, coalesce(x.answers_close, '')::text as answers_close
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
left join members dm on dm.tenant_id = x.tenant_id and dm.id = x.decided_by
where x.element_id = $1;

-- name: ReviewByIDForUpdate :one
select e.id, e.ref, e.title, rt.id as type_id, rt.key as type_key, rt.name as type_name, rt.scope, coalesce(x.unit_id::text, '')::text as unit_id, coalesce(t.name, aa.name, '')::text as team, t.manager_id as lead_id,
       rt.sla_days, rt.deciders, rt.outcomes, x.template_id, coalesce(x.request_id, x.project_id) as request_id, coalesce(x.impact_id, x.work_package_id) as impact_id,
       x.mandatory, x.stage, x.answers,
       x.submitted_at, x.due_on, x.compile_due_on, x.paused_on, x.outcome, x.outcome_label, x.outcome_polarity, x.decision_note, x.decided_at,
       x.decided_by, x.superseded_by, x.opened_by_rule, x.required_missing, rt.escalation_days, rt.reminder_days, rt.compile_days,
       x.reminded_at, x.overdue_notified_at, x.escalated_at, coalesce(o.category, '') as element_state_cat, coalesce(o.name, '') as element_state, e.created_at as element_created_at,
       e.version as element_version, e.process_version_id as element_process_ver,
       (select se.ref from elements se join spaces ss on ss.tenant_id = se.tenant_id and ss.id = se.space_id where (se.confidential_root_id is null or conf_viewer_ok(se.confidential_root_id)) and se.id = x.superseded_by) as superseded_by_key,
       dm.display_name as decided_by_name, (x.project_id is not null)::bool as on_project, coalesce(x.answers_close, '')::text as answers_close
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
left join members dm on dm.tenant_id = x.tenant_id and dm.id = x.decided_by
where x.element_id = $1
for update of x;

-- name: ReviewsForSLA :many
select e.id, e.ref, e.title, rt.id as type_id, rt.key as type_key, rt.name as type_name, rt.scope, coalesce(x.unit_id::text, '')::text as unit_id, coalesce(t.name, aa.name, '')::text as team, t.manager_id as lead_id,
       rt.sla_days, rt.deciders, rt.outcomes, x.template_id, coalesce(x.request_id, x.project_id) as request_id, coalesce(x.impact_id, x.work_package_id) as impact_id,
       x.mandatory, x.stage, x.answers,
       x.submitted_at, x.due_on, x.compile_due_on, x.paused_on, x.outcome, x.outcome_label, x.outcome_polarity, x.decision_note, x.decided_at,
       x.decided_by, x.superseded_by, x.opened_by_rule, x.required_missing, rt.escalation_days, rt.reminder_days, rt.compile_days,
       x.reminded_at, x.overdue_notified_at, x.escalated_at, coalesce(o.category, '') as element_state_cat, coalesce(o.name, '') as element_state, e.created_at as element_created_at,
       e.version as element_version, e.process_version_id as element_process_ver,
       (select se.ref from elements se join spaces ss on ss.tenant_id = se.tenant_id and ss.id = se.space_id where (se.confidential_root_id is null or conf_viewer_ok(se.confidential_root_id)) and se.id = x.superseded_by) as superseded_by_key,
       dm.display_name as decided_by_name, (x.project_id is not null)::bool as on_project, coalesce(x.answers_close, '')::text as answers_close
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
left join members dm on dm.tenant_id = x.tenant_id and dm.id = x.decided_by
where x.stage in ('submitted','exam') and x.due_on is not null and (x.escalated_at is null or (x.watched_at is null and rt.watch_days is not null))
for update of x skip locked;
