-- name: ListCampaigns :many
-- Una campagna con il riepilogo. Le tre letture (elenco, per numero o identificativo, con blocco) hanno le stesse colonne.
-- only_mine: chi non vede tutto legge solo le campagne non in bozza in cui ha voci; with_drafts: le bozze le vede chi gestisce.
select c.id, c.number, c.kind, c.title, c.description, c.status, c.scope, c.default_reviewer_id, dr.display_name as default_reviewer_name,
       c.reviewers, case when c.due_on is null then null else to_char(c.due_on, 'YYYY-MM-DD') end as due_on, c.reminder_days, c.undecided,
       c.evidence_valid_days, c.evidence, c.evidence_note,
       c.created_by, cb.display_name as created_by_name, c.created_at, c.launched_by, lb.display_name as launched_by_name, c.launched_at,
       c.closed_by, xb.display_name as closed_by_name, c.closed_at,
       c.status = 'open' and c.due_on is not null and c.due_on < current_date as overdue,
       (select jsonb_build_object(
          'total', count(*),
          'pending', count(*) filter (where i.decision = 'pending'),
          'keep', count(*) filter (where i.decision = 'keep'),
          'revoke', count(*) filter (where i.decision = 'revoke'),
          'auto_keep', count(*) filter (where i.decision = 'keep' and i.auto_decided),
          'auto_revoke', count(*) filter (where i.decision = 'revoke' and i.auto_decided),
          'applied', count(*) filter (where i.outcome in ('applied', 'idp_done', 'app_verified', 'manual_done', 'gone')),
          'to_apply', count(*) filter (where i.outcome = 'to_apply'),
          'idp_todo', count(*) filter (where i.outcome = 'idp_todo'),
          'app_requested', count(*) filter (where i.outcome = 'app_requested'),
          'failed', count(*) filter (where i.outcome = 'failed'),
          'reviewers', count(distinct i.reviewer_id),
          'unassigned', count(*) filter (where i.reviewer_id is null and i.decision = 'pending'))
        from access_review_items i where i.campaign_id = c.id) as counts,
       (select count(*) from access_review_items i where i.campaign_id = c.id and i.reviewer_id = sqlc.narg(viewer)::uuid and i.decision = 'pending') as mine,
       coalesce((select jsonb_object_agg(r.key, m.display_name) from jsonb_each_text(c.reviewers) r
                 join members m on m.id = r.value::uuid), '{}') as reviewer_names
from access_campaigns c
left join members dr on dr.tenant_id = c.tenant_id and dr.id = c.default_reviewer_id
left join members cb on cb.tenant_id = c.tenant_id and cb.id = c.created_by
left join members lb on lb.tenant_id = c.tenant_id and lb.id = c.launched_by
left join members xb on xb.tenant_id = c.tenant_id and xb.id = c.closed_by
where (not sqlc.arg(only_mine)::bool or (c.status <> 'draft' and exists (
        select 1 from access_review_items i where i.campaign_id = c.id and i.reviewer_id = sqlc.narg(viewer)::uuid)))
  and (sqlc.arg(only_mine)::bool or sqlc.arg(with_drafts)::bool or c.status <> 'draft')
order by (c.status = 'closed'), c.number desc limit 500;

-- name: CampaignByRef :one
-- Per numero o per identificativo: dei due parametri ne arriva uno solo.
select c.id, c.number, c.kind, c.title, c.description, c.status, c.scope, c.default_reviewer_id, dr.display_name as default_reviewer_name,
       c.reviewers, case when c.due_on is null then null else to_char(c.due_on, 'YYYY-MM-DD') end as due_on, c.reminder_days, c.undecided,
       c.evidence_valid_days, c.evidence, c.evidence_note,
       c.created_by, cb.display_name as created_by_name, c.created_at, c.launched_by, lb.display_name as launched_by_name, c.launched_at,
       c.closed_by, xb.display_name as closed_by_name, c.closed_at,
       c.status = 'open' and c.due_on is not null and c.due_on < current_date as overdue,
       (select jsonb_build_object(
          'total', count(*),
          'pending', count(*) filter (where i.decision = 'pending'),
          'keep', count(*) filter (where i.decision = 'keep'),
          'revoke', count(*) filter (where i.decision = 'revoke'),
          'auto_keep', count(*) filter (where i.decision = 'keep' and i.auto_decided),
          'auto_revoke', count(*) filter (where i.decision = 'revoke' and i.auto_decided),
          'applied', count(*) filter (where i.outcome in ('applied', 'idp_done', 'app_verified', 'manual_done', 'gone')),
          'to_apply', count(*) filter (where i.outcome = 'to_apply'),
          'idp_todo', count(*) filter (where i.outcome = 'idp_todo'),
          'app_requested', count(*) filter (where i.outcome = 'app_requested'),
          'failed', count(*) filter (where i.outcome = 'failed'),
          'reviewers', count(distinct i.reviewer_id),
          'unassigned', count(*) filter (where i.reviewer_id is null and i.decision = 'pending'))
        from access_review_items i where i.campaign_id = c.id) as counts,
       (select count(*) from access_review_items i where i.campaign_id = c.id and i.reviewer_id = sqlc.narg(viewer)::uuid and i.decision = 'pending') as mine,
       coalesce((select jsonb_object_agg(r.key, m.display_name) from jsonb_each_text(c.reviewers) r
                 join members m on m.id = r.value::uuid), '{}') as reviewer_names
from access_campaigns c
left join members dr on dr.tenant_id = c.tenant_id and dr.id = c.default_reviewer_id
left join members cb on cb.tenant_id = c.tenant_id and cb.id = c.created_by
left join members lb on lb.tenant_id = c.tenant_id and lb.id = c.launched_by
left join members xb on xb.tenant_id = c.tenant_id and xb.id = c.closed_by
where c.number = sqlc.narg(number)::int or c.id = sqlc.narg(id)::uuid;
