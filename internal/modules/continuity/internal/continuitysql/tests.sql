-- name: TestDetail :one
select x.test_type, x.planned_on, x.executed_on, x.outcome, x.rto_measured_minutes, x.rpo_measured_minutes, x.notes, x.findings,
  x.evidence_note, x.subject_id, se.ref::text as subject_ref, se.title as subject_title, st.key as subject_type,
  (select ev.ref from elements ev join spaces es on es.tenant_id = ev.tenant_id and es.id = ev.space_id where ev.id = x.evidence_id) as evidence_ref
from ext_resilience_test x join elements se on se.tenant_id = x.tenant_id and se.id = x.subject_id
join element_types st on st.tenant_id = se.tenant_id and st.id = se.type_id
join spaces ss on ss.tenant_id = se.tenant_id and ss.id = se.space_id where x.element_id = sqlc.arg(element_id);

-- name: FindingWork :one
select pl.target_ref, coalesce(e.title, pl.target_label)::text as title, coalesce(o.name, '')::text as state from problem_links pl
left join elements e on e.tenant_id = pl.tenant_id and e.id = pl.target_element_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where pl.source_kind = 'continuity' and pl.source_ref = sqlc.arg(source_ref) and pl.action = 'work_item' order by pl.created_at desc limit 1;

-- name: InsertTest :exec
insert into ext_resilience_test (tenant_id, element_id, subject_id, test_type, planned_on) values (app_tenant(), sqlc.arg(element_id), sqlc.arg(subject_id), sqlc.arg(test_type), sqlc.arg(planned_on)::text::date);

-- name: SetElementDue :exec
update elements set due_at = sqlc.narg(due_at) where id = sqlc.arg(id);

-- name: UpdateTest :exec
update ext_resilience_test set
  test_type = coalesce(sqlc.narg(test_type)::text, test_type),
  planned_on = case when sqlc.arg(planned_set)::bool then sqlc.narg(planned_on)::text::date else planned_on end,
  executed_on = case when sqlc.arg(executed_set)::bool then sqlc.narg(executed_on)::text::date else executed_on end,
  rto_measured_minutes = case when sqlc.arg(rto_set)::bool then sqlc.narg(rto)::int else rto_measured_minutes end,
  rpo_measured_minutes = case when sqlc.arg(rpo_set)::bool then sqlc.narg(rpo)::int else rpo_measured_minutes end,
  outcome = case when sqlc.arg(outcome_set)::bool then sqlc.narg(outcome)::text else outcome end,
  findings = coalesce(sqlc.narg(findings)::jsonb, findings),
  notes = coalesce(sqlc.narg(notes)::text, notes)
where element_id = sqlc.arg(element_id);

-- name: TouchTestElement :exec
update elements set version = version + 1, updated_at = now(), updated_by = sqlc.narg(updated_by),
  due_at = coalesce((select planned_on from ext_resilience_test where element_id = sqlc.arg(id)), due_at) where id = sqlc.arg(id);

-- name: TestForGuard :one
select outcome, executed_on, jsonb_array_length(findings)::int as findings from ext_resilience_test where element_id = sqlc.arg(element_id);

-- name: TestForEvidence :one
select x.outcome, x.executed_on, x.evidence_id, se.ref::text as subject_ref, st.key as subject_type, e.title, x.test_type,
  x.rto_measured_minutes, x.rpo_measured_minutes
from ext_resilience_test x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join elements se on se.tenant_id = x.tenant_id and se.id = x.subject_id
join element_types st on st.tenant_id = se.tenant_id and st.id = se.type_id
join spaces ss on ss.tenant_id = se.tenant_id and ss.id = se.space_id where x.element_id = sqlc.arg(element_id);

-- name: LinkEvidence :exec
update ext_resilience_test set evidence_id = (select e.id from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
  where e.id = element_ref_id(sqlc.arg(evidence_ref)::text)), evidence_note = '' where element_id = sqlc.arg(element_id);

-- name: SetEvidenceNote :exec
update ext_resilience_test set evidence_note = sqlc.arg(note) where element_id = sqlc.arg(element_id);

-- name: TestFacts :one
select test_type, outcome, rto_measured_minutes, rpo_measured_minutes from ext_resilience_test where element_id = sqlc.arg(element_id);

-- name: FindingSubject :one
select x.findings, x.subject_id, st.key as subject_type, se.title as subject_title, a.owner_team_id
from ext_resilience_test x join elements se on se.tenant_id = x.tenant_id and se.id = x.subject_id
join element_types st on st.tenant_id = se.tenant_id and st.id = se.type_id
left join ext_application a on a.tenant_id = x.tenant_id and a.element_id = x.subject_id
where x.element_id = sqlc.arg(element_id);
