-- name: LockItems :many
select id, kind, member_id, group_id, role_id, assignment_id, application_id, account_id, app_role, reviewer_id, decision, outcome
from access_review_items where campaign_id = sqlc.arg(campaign_id)::uuid and id = any(sqlc.arg(ids)::uuid[]) order by id for update;

-- name: SetItemDecision :exec
-- Una nuova decisione azzera l'esito della precedente.
update access_review_items set decision = sqlc.arg(decision), note = sqlc.arg(note), decided_by = sqlc.narg(decided_by)::uuid, decided_at = now(),
    auto_decided = false, outcome = 'none', outcome_code = '' where id = sqlc.arg(id);

-- name: SetItemOutcome :exec
-- Chi ha eseguito la revoca e quando si registra solo se l'ha eseguita la persona (by_actor).
update access_review_items set outcome = sqlc.arg(outcome), outcome_code = sqlc.arg(outcome_code),
    outcome_by = case when sqlc.arg(by_actor)::bool then sqlc.narg(outcome_by)::uuid end,
    outcome_at = case when sqlc.arg(by_actor)::bool then now() end where id = sqlc.arg(id);

-- name: ResolveItem :exec
update access_review_items set outcome = sqlc.arg(outcome), outcome_code = 'manual', outcome_note = sqlc.arg(outcome_note),
    outcome_by = sqlc.narg(outcome_by)::uuid, outcome_at = now() where id = sqlc.arg(id);

-- name: ReassignItem :exec
update access_review_items set reviewer_id = sqlc.arg(reviewer_id), reminded_at = now() where id = sqlc.arg(id);

-- name: ItemNote :one
select note from access_review_items where id = $1;

-- name: PendingItemIDs :many
select id from access_review_items where campaign_id = $1 and decision = 'pending';

-- name: SetAutoDecision :exec
-- Alla chiusura le voci non decise seguono la regola della campagna.
update access_review_items set decision = sqlc.arg(decision), auto_decided = true, decided_by = sqlc.narg(decided_by)::uuid, decided_at = now()
where id = any(sqlc.arg(ids)::uuid[]);

-- name: CountItems :one
-- Il riepilogo di una campagna, o di una sua applicazione se app_id c'è.
select count(*) as total,
       count(*) filter (where decision = 'keep' and not auto_decided) as keep,
       count(*) filter (where decision = 'revoke' and not auto_decided) as revoke,
       count(*) filter (where auto_decided) as auto,
       count(*) filter (where auto_decided and decision = 'keep') as auto_keep,
       count(*) filter (where auto_decided and decision = 'revoke') as auto_revoke,
       count(*) filter (where outcome in ('applied', 'gone', 'idp_done', 'app_verified', 'manual_done')) as applied,
       count(*) filter (where outcome = 'idp_todo') as idp,
       count(*) filter (where outcome = 'app_requested') as app,
       count(*) filter (where outcome = 'to_apply') as to_apply,
       count(*) filter (where outcome = 'failed') as failed,
       count(distinct coalesce(decided_by, reviewer_id)) as reviewers
from access_review_items where campaign_id = sqlc.arg(campaign_id)::uuid and (sqlc.narg(app_id)::uuid is null or application_id = sqlc.narg(app_id)::uuid);

-- name: InsertReviewItem :batchexec
insert into access_review_items (tenant_id, id, campaign_id, kind, member_id, group_id, role_id, assignment_id, application_id,
    account_id, app_role, subject_label, target_label, snapshot, reviewer_id, reminded_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(campaign_id), sqlc.arg(kind), sqlc.narg(member_id)::uuid, sqlc.narg(group_id)::uuid,
    sqlc.narg(role_id)::uuid, sqlc.narg(assignment_id)::uuid, sqlc.narg(application_id)::uuid, sqlc.narg(account_id)::uuid,
    sqlc.arg(app_role), sqlc.arg(subject_label), sqlc.arg(target_label), sqlc.arg(snapshot)::jsonb, sqlc.narg(reviewer_id)::uuid, now());

-- name: ActiveMemberIDs :many
-- Chi può essere revisore: i membri attivi con un account.
select id from members where status = 'active' and account_id is not null;
