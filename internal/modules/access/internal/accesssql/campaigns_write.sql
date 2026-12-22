-- name: ReviewerHasItems :one
select exists (select 1 from access_review_items where campaign_id = sqlc.arg(campaign_id)::uuid and reviewer_id = sqlc.narg(viewer)::uuid);

-- name: ActiveReviewerExists :one
select exists (select 1 from members where id = sqlc.arg(id)::uuid and status = 'active' and account_id is not null);

-- name: LockCampaignNumbers :exec
select pg_advisory_xact_lock(hashtext('access_campaigns:' || app_tenant()::text));

-- name: InsertCampaign :exec
-- Il numero è il successivo della numerazione dell'organizzazione (la sequenza è protetta da LockCampaignNumbers).
insert into access_campaigns (tenant_id, id, number, kind, title, description, scope, default_reviewer_id, reviewers,
    due_on, reminder_days, undecided, evidence_valid_days, created_by)
values (app_tenant(), sqlc.arg(id), (select coalesce(max(number), 0) + 1 from access_campaigns), sqlc.arg(kind), sqlc.arg(title),
    sqlc.arg(description), sqlc.arg(scope)::jsonb, sqlc.narg(default_reviewer_id)::uuid, sqlc.arg(reviewers)::jsonb,
    sqlc.narg(due_on)::text::date, sqlc.arg(reminder_days), sqlc.arg(undecided), sqlc.arg(evidence_valid_days), sqlc.narg(created_by)::uuid);

-- name: UpdateCampaign :exec
-- Cambiando la scadenza l'avviso di ritardo già dato non vale più.
update access_campaigns set title = sqlc.arg(title), description = sqlc.arg(description), scope = sqlc.arg(scope)::jsonb,
    default_reviewer_id = sqlc.narg(default_reviewer_id)::uuid, reviewers = sqlc.arg(reviewers)::jsonb,
    due_on = sqlc.narg(due_on)::text::date, reminder_days = sqlc.arg(reminder_days), undecided = sqlc.arg(undecided),
    evidence_valid_days = sqlc.arg(evidence_valid_days),
    overdue_noticed_on = case when sqlc.narg(due_on)::text::date is distinct from due_on then null else overdue_noticed_on end
where id = sqlc.arg(id);

-- name: DeleteCampaign :exec
delete from access_campaigns where id = $1;

-- name: OpenCampaign :exec
update access_campaigns set status = 'open', launched_by = sqlc.narg(launched_by)::uuid, launched_at = now() where id = sqlc.arg(id);

-- name: CloseCampaign :exec
update access_campaigns set status = 'closed', closed_by = sqlc.narg(closed_by)::uuid, closed_at = now() where id = sqlc.arg(id);

-- name: SetCampaignEvidence :exec
update access_campaigns set evidence = sqlc.arg(evidence)::jsonb, evidence_note = sqlc.arg(evidence_note) where id = sqlc.arg(id);
