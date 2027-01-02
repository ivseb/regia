-- name: Passages :many
-- I cambi di fase dei progetti, dal più vecchio. open_gates sono le chiavi dei controlli aperti (dai passaggi che le
-- registrano), open_checks le frasi lette da chi è passato lo stesso.
select a.id, a.element_id as project_id, coalesce(a.removed->>'name', '')::text as from_phase, coalesce(a.added->>'name', '')::text as to_phase,
  a.created_at, coalesce(m.display_name, '')::text as who, coalesce(a.added->>'comment', '')::text as comment,
  (a.added ? 'gates_overridden' or a.added ? 'warnings' or coalesce((a.added->>'override')::boolean, false))::boolean as forced,
  array(select jsonb_array_elements_text(coalesce(a.added->'gates_overridden', '[]'::jsonb) || coalesce(a.added->'warnings', '[]'::jsonb)))::text[] as open_checks,
  array(select jsonb_array_elements_text(coalesce(a.added->'gates_open', '[]'::jsonb)))::text[] as open_gates
from activities a
left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
where a.element_id = any(@project_ids::uuid[]) and a.kind = 'state'
order by a.element_id, a.created_at, a.id;

-- name: Reviews :many
select x.element_id as id, x.project_id::text as project_id, e.ref::text as key, rt.key as type_key, rt.name as type_name, x.stage, x.mandatory,
  coalesce(u.name, aa.name, '')::text as team, coalesce(lead.display_name, '')::text as lead, coalesce(wp.title, '')::text as part,
  e.created_at, x.submitted_at, x.due_on, x.compile_due_on, x.decided_at, x.outcome_polarity,
  x.paused_days, rt.sla_days, rt.compile_days,
  coalesce((select array_agg(distinct coalesce(m.display_name, g.name)) from role_assignments ra
    join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = any(@compile_roles::text[])
    left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
    left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
    where ra.element_id = x.element_id and coalesce(m.display_name, g.name) is not null), '{}')::text[] as compilers
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
left join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id
left join members lead on lead.tenant_id = u.tenant_id and lead.id = u.manager_id and lead.status = 'active'
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
left join elements wp on wp.tenant_id = x.tenant_id and wp.id = x.work_package_id and (wp.confidential_root_id is null or conf_viewer_ok(wp.confidential_root_id))
where x.project_id = any(@project_ids::uuid[]) and x.stage <> 'cancelled' and x.superseded_by is null
order by x.project_id, e.created_at, e.number;

-- name: Approvals :many
-- Le approvazioni del progetto e delle sue voci. team è chi decide il passo aperto detto per ruolo, gruppo o organo;
-- people le persone, che chi compone la pagina mostra solo se l'approvazione è in ritardo.
select q.id, sc.project_id::text as project_id, (sc.element_id = sc.project_id)::boolean as on_project, e.title, q.stage, q.subject, q.status,
  q.requested_at, q.closed_at, q.due_at, q.reminded_at, coalesce(w.team, '')::text as team, coalesce(w.people, '{}')::text[] as people
from project_scope(@project_ids::uuid[]) sc
join approval_requests q on q.element_id = sc.element_id
join elements e on e.tenant_id = q.tenant_id and e.id = q.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join lateral (
  select string_agg(distinct coalesce(r.name, g.name, b.name), ', ') as team,
    array_agg(distinct m.display_name) filter (where m.id is not null) as people
  from approval_steps st
  left join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
  left join groups g on g.tenant_id = st.tenant_id and g.id = st.approver_group_id
  left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
  left join approval_step_assignees a on a.tenant_id = st.tenant_id and a.step_id = st.id
  left join members m on m.tenant_id = st.tenant_id and m.id = coalesce(a.member_id, st.approver_member_id)
  where st.request_id = q.id and st.decision = 'pending'
    and st.ordinal = (select min(n.ordinal) from approval_steps n where n.request_id = q.id and n.decision = 'pending')) w on q.status = 'pending'
where q.status in ('pending', 'approved', 'approved_with_conditions', 'rejected')
order by sc.project_id, q.requested_at, q.id;

-- name: PlanGates :many
-- Un cancello senza firma non ha una richiesta: vale il momento in cui si è aperto.
select ph.id, ph.project_id, ph.name, ph.gate_status, ph.waiver, ph.gate_request_id as request_id, q.requested_at, coalesce(q.closed_at, ph.closed_at) as closed_at, q.due_at, coalesce(m.display_name, '')::text as requested_by
from plan_phases ph
left join approval_requests q on q.tenant_id = ph.tenant_id and q.id = ph.gate_request_id
left join members m on m.tenant_id = q.tenant_id and m.id = q.requested_by
where ph.project_id = any(@project_ids::uuid[]) and ph.gate_enabled and (ph.gate_status in ('pending', 'approved') or ph.waiver <> '')
order by ph.project_id, ph.ordinal;

-- name: Documents :many
-- I documenti che il piano documentale chiede. phase_over: la fase del piano a cui servono è già chiusa; phase_later: non è
-- ancora cominciata, e il documento non è dovuto.
select d.project_id, e.title, (d.status = 'accepted')::boolean as approved, coalesce(ph.name, '')::text as phase,
  coalesce(am.display_name, ag.name, '')::text as author,
  coalesce(ph.closed_at is not null or ph.gate_status = 'approved', false)::boolean as phase_over,
  coalesce(ph.ordinal > (select min(o.ordinal) from plan_phases o where o.project_id = d.project_id and o.closed_at is null and o.gate_status <> 'approved'), false)::boolean as phase_later
from ext_deliverable d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
left join members am on am.tenant_id = d.tenant_id and am.id = d.author_member_id
left join groups ag on ag.tenant_id = d.tenant_id and ag.id = d.author_group_id
where d.project_id = any(@project_ids::uuid[]) and d.internal and d.status <> 'cancelled' and not d.no_longer_required
order by d.project_id, ph.ordinal nulls last, e.number;

-- name: Reports :many
select sc.element_id as project_id, sc.next_due, coalesce(sc.frequency, (select rs.frequency from report_settings rs limit 1), 'biweekly')::text as frequency,
  lr.submitted_at as last_sent
from status_report_schedules sc
left join lateral (select r.submitted_at from status_reports r where r.element_id = sc.element_id and r.status = 'submitted' order by r.submitted_at desc nulls last limit 1) lr on true
where sc.element_id = any(@project_ids::uuid[]);

-- name: Holders :many
-- Chi ha un ruolo sui progetti; person è falso per un gruppo o un'unità.
select ra.element_id::text as project_id, coalesce(r.key, '')::text as role_key, r.name as role_name, coalesce(m.id::text, g.id::text, u.id::text, '')::text as holder_id,
  coalesce(m.display_name, g.name, u.name, '')::text as name, (m.id is not null)::boolean as person
from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
left join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.holder_unit_id
where ra.element_id = any(@project_ids::uuid[]) and assignment_active(ra.valid_from, ra.expires_at)
order by ra.element_id, ra.created_at, ra.id;

-- name: Departments :many
-- Il reparto che ha chiesto il lavoro: quello delle richieste, o l'unità del progetto nato senza.
select pr.project_id::text as project_id, u.id, u.name from project_requests pr
join ext_demand d on d.tenant_id = pr.tenant_id and d.element_id = pr.request_id
join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
where pr.project_id = any(@project_ids::uuid[])
union
select e.id::text, u.id, u.name from elements e
join org_units u on u.tenant_id = e.tenant_id and u.id = e.unit_id
where e.id = any(@project_ids::uuid[]) and not exists (select 1 from project_requests pr where pr.project_id = e.id)
order by 1, 3;

-- name: RoleNames :many
select key::text as key, name from roles where key is not null;

-- name: ProcessPhases :many
-- Le fasi dei processi con cui lavorano i progetti, versione per versione. Dalle fasi finali non si esce: non hanno un tempo.
select v.id as version_id, v.process_id, p.name as process, v.number, ph.ordinal::int as ordinal, coalesce(ph.def->>'name', '')::text as phase,
  coalesce((ph.def->>'max_days')::int, 0)::int as max_days
from process_versions v
join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
cross join lateral jsonb_array_elements(coalesce(v.definition->'phases', '[]'::jsonb)) with ordinality as ph(def, ordinal)
where v.id = any(@version_ids::uuid[]) and not coalesce((ph.def->>'off_path')::boolean, false)
  and coalesce(ph.def->>'category', '') not in ('done', 'cancelled')
order by v.process_id, v.number, ph.ordinal;
