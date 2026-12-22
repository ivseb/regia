-- name: ListItems :many
-- Le voci di una campagna. Ogni filtro facoltativo arriva nullo quando non c'è.
-- own_only: chi non vede tutto legge solo le voci di cui è revisore; reviewer_none: le voci senza revisore;
-- open_outcomes: le revoche ancora in corso; pattern: ricerca per sottostringa già con i caratteri speciali protetti.
select i.id, i.kind, i.member_id, i.group_id, i.role_id, i.application_id, i.account_id, i.app_role,
       i.subject_label, i.target_label, i.snapshot, i.reviewer_id, rv.display_name as reviewer_name, i.decision, i.decided_by, db.display_name as decided_by_name,
       i.decided_at, i.auto_decided, i.note, i.outcome, i.outcome_code, i.outcome_note, i.outcome_by, ob.display_name as outcome_by_name, i.outcome_at,
       c.number as campaign_number, c.title as campaign_title, c.status as campaign_status
from access_review_items i
join access_campaigns c on c.tenant_id = i.tenant_id and c.id = i.campaign_id
left join members rv on rv.tenant_id = i.tenant_id and rv.id = i.reviewer_id
left join members db on db.tenant_id = i.tenant_id and db.id = i.decided_by
left join members ob on ob.tenant_id = i.tenant_id and ob.id = i.outcome_by
where i.campaign_id = sqlc.arg(campaign_id)::uuid
  and (not sqlc.arg(own_only)::bool or i.reviewer_id = sqlc.narg(viewer)::uuid)
  and (not sqlc.arg(reviewer_none)::bool or i.reviewer_id is null)
  and (sqlc.narg(reviewer_id)::uuid is null or i.reviewer_id = sqlc.narg(reviewer_id)::uuid)
  and (sqlc.narg(decision)::text is null or i.decision = sqlc.narg(decision)::text)
  and (not sqlc.arg(open_outcomes)::bool or i.outcome in ('to_apply', 'idp_todo', 'app_requested', 'failed'))
  and (sqlc.narg(outcome)::text is null or i.outcome = sqlc.narg(outcome)::text)
  and (sqlc.narg(kind)::text is null or i.kind = sqlc.narg(kind)::text)
  and (sqlc.narg(pattern)::text is null or (i.subject_label ilike sqlc.narg(pattern)::text or i.target_label ilike sqlc.narg(pattern)::text
       or i.snapshot->>'email' ilike sqlc.narg(pattern)::text or i.snapshot->>'account_key' ilike sqlc.narg(pattern)::text))
order by (i.decision <> 'pending'), lower(i.subject_label), lower(i.target_label) limit 5000;

-- name: MineItems :many
-- Le voci da decidere di un revisore, nelle campagne aperte (stesse colonne di ListItems).
select i.id, i.kind, i.member_id, i.group_id, i.role_id, i.application_id, i.account_id, i.app_role,
       i.subject_label, i.target_label, i.snapshot, i.reviewer_id, rv.display_name as reviewer_name, i.decision, i.decided_by, db.display_name as decided_by_name,
       i.decided_at, i.auto_decided, i.note, i.outcome, i.outcome_code, i.outcome_note, i.outcome_by, ob.display_name as outcome_by_name, i.outcome_at,
       c.number as campaign_number, c.title as campaign_title, c.status as campaign_status
from access_review_items i
join access_campaigns c on c.tenant_id = i.tenant_id and c.id = i.campaign_id
left join members rv on rv.tenant_id = i.tenant_id and rv.id = i.reviewer_id
left join members db on db.tenant_id = i.tenant_id and db.id = i.decided_by
left join members ob on ob.tenant_id = i.tenant_id and ob.id = i.outcome_by
where i.reviewer_id = sqlc.narg(viewer)::uuid and c.status = 'open'
  and (i.decision = 'pending' or i.outcome in ('to_apply', 'failed'))
order by c.due_on nulls last, c.number, lower(i.subject_label), lower(i.target_label) limit 5000;
