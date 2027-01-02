-- name: SubmitReview :exec
update ext_review set stage = $2, submitted_at = now(), due_on = sqlc.arg(due_on)::date, watched_at = null where element_id = $1;

-- name: SubmitReviewToAnswers :exec
-- Inviata senza scadenza e senza data di consegna al team: il team, per ora, non c'entra.
update ext_review set stage = sqlc.arg(stage)::text, answers_close = 'pending', watched_at = null where element_id = $1;

-- name: SetAnswersClose :exec
update ext_review set answers_close = sqlc.narg(answers_close)::text where element_id = $1;

-- name: PauseReviewStage :exec
update ext_review set stage = sqlc.arg(stage)::text,
  paused_on = case when due_on is not null and stage in ('submitted','exam') then sqlc.arg(today)::date else paused_on end,
  -- La palla torna a chi compila: il suo termine riparte, se il tipo ne ha uno.
  compile_due_on = sqlc.narg(compile_due_on)::date, compile_reminded_at = null, compile_overdue_at = null, watched_at = null
where element_id = $1;

-- name: CancelReview :exec
update ext_review set stage = 'cancelled' where element_id = $1;

-- name: ResumeReviewShifted :exec
update ext_review set stage = sqlc.arg(stage)::text, paused_on = null, due_on = sqlc.arg(due_on)::date,
  paused_days = paused_days + sqlc.arg(paused_days)::int,
  reminded_at = case when sqlc.arg(restart_alerts)::bool then null else reminded_at end,
  overdue_notified_at = case when sqlc.arg(restart_alerts)::bool then null else overdue_notified_at end,
  watched_at = null
where element_id = $1;

-- name: ResumeReview :exec
update ext_review set stage = $2, paused_on = null where element_id = $1;

-- name: ConcludeReview :exec
update ext_review set stage = 'concluded', outcome = $2, outcome_label = $3, outcome_polarity = $4,
  decision_note = $5, decided_at = now(), decided_by = $6 where element_id = $1;

-- name: SLATenants :many
select distinct tenant_id::text from ext_review
where (stage in ('submitted','exam') and due_on is not null and (escalated_at is null or watched_at is null))
   or (stage in ('compile','clarification') and compile_due_on is not null and (compile_overdue_at is null or watched_at is null));

-- name: ReviewsToCompile :many
-- Le valutazioni che aspettano chi compila e hanno un termine: il progetto o la richiesta che le chiede dev'essere ancora aperto.
select x.element_id::text as id, x.compile_due_on::date as due_on, (x.compile_reminded_at is not null)::bool as reminded,
  (x.compile_overdue_at is not null)::bool as overdue, coalesce(t.name, aa.name, '')::text as team, rt.reminder_days
from ext_review x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
left join org_units t on t.tenant_id = x.tenant_id and t.id = x.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
where x.stage in ('compile','clarification') and x.compile_due_on is not null and x.superseded_by is null
  and (x.compile_overdue_at is null or (x.watched_at is null and rt.watch_days is not null))
  and not exists (select 1 from elements su where su.tenant_id = x.tenant_id
    and su.id = coalesce(x.request_id, x.project_id) and su.resolved_at is not null)
for update of x skip locked;

-- name: MarkCompileReminded :exec
update ext_review set compile_reminded_at = now() where element_id = $1;

-- name: MarkCompileOverdue :exec
update ext_review set compile_overdue_at = now(), compile_reminded_at = coalesce(compile_reminded_at, now()) where element_id = $1;

-- name: ReviewWatch :one
-- Chi si avvisa dopo qualche giorno di ritardo: i ruoli scelti sul tipo, cercati sul progetto o sulla richiesta.
select rt.watch_days, rt.watch_roles, coalesce(x.project_id, x.request_id)::text as subject_id
from ext_review x join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
where x.element_id = $1 and x.watched_at is null and rt.watch_days is not null and cardinality(rt.watch_roles) > 0;

-- name: WatchHolders :many
select distinct ra.member_id, ra.group_id from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where ra.element_id = sqlc.arg(element_id)::uuid and r.key = any(sqlc.arg(roles)::text[]) and (ra.member_id is not null or ra.group_id is not null);

-- name: MarkWatched :exec
update ext_review set watched_at = now() where element_id = $1;

-- name: MarkReminded :exec
update ext_review set reminded_at = now() where element_id = $1;

-- name: MarkOverdueNotified :exec
update ext_review set overdue_notified_at = now(), reminded_at = coalesce(reminded_at, now()) where element_id = $1;

-- name: MarkEscalated :exec
update ext_review set escalated_at = now() where element_id = $1;

-- name: TouchElement :exec
update elements set version = version + 1, updated_by = $2 where id = $1;
