-- name: InsertAnswer :exec
insert into questionnaire_answers (tenant_id, review_id, question_key, value, source, answered_by, ai_proposal_id, ai_edited)
values (app_tenant(), sqlc.arg(review_id), sqlc.arg(question_key), sqlc.narg(value), sqlc.arg(source), sqlc.narg(answered_by), sqlc.narg(ai_proposal_id), sqlc.arg(ai_edited));

-- name: UpdateReviewAnswers :exec
update ext_review set answers = $2, required_total = $3, required_missing = $4 where element_id = $1;

-- name: SupersedeAIProposalsOfQuestions :exec
update questionnaire_ai_proposals set status = 'superseded', decided_at = now()
where review_id = $1 and status = 'proposed' and question_key = any(sqlc.arg(questions)::text[]);

-- name: AnswerHistory :many
select a.id, a.question_key, a.value, a.source, a.ai_edited, m.display_name as answered_by_name, a.answered_at
from questionnaire_answers a left join members m on m.tenant_id = a.tenant_id and m.id = a.answered_by
where a.review_id = $1 and (sqlc.arg(question)::text = '' or a.question_key = sqlc.arg(question)::text) order by a.id desc limit 500;

-- name: UploadedAttachmentCount :one
select count(*) from attachments where element_id = $1 and id::text = any(sqlc.arg(ids)::text[]) and removed_at is null;

-- name: ReviewAttachments :many
select id::text as id, name, size_bytes as size from attachments where element_id = $1 and removed_at is null order by created_at;

-- name: InsertRulePrescription :exec
insert into review_prescriptions (tenant_id, id, review_id, source, rule_key, text, category, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(review_id), 'rule', sqlc.arg(rule_key)::text, sqlc.arg(text), sqlc.arg(category), sqlc.narg(created_by))
on conflict (tenant_id, review_id, rule_key) where source = 'rule' do nothing;

-- name: DeleteStaleRulePrescriptions :exec
delete from review_prescriptions where review_id = $1 and source = 'rule' and status = 'proposed'
  and not (rule_key = any(sqlc.arg(keys)::text[]));

-- name: UpsertRequirementProposal :exec
insert into review_requirement_proposals (tenant_id, review_id, rule_key, title, text, category, method, check_key)
select app_tenant(), sqlc.arg(review_id)::uuid, sqlc.arg(rule_key)::text, sqlc.arg(title)::text, sqlc.arg(text)::text, sqlc.arg(category)::text, sqlc.arg(method)::text, sqlc.narg(check_key)::text
where not exists (select 1 from review_prescriptions where review_id = sqlc.arg(review_id)::uuid and source = 'rule' and rule_key = sqlc.arg(rule_key)::text and status <> 'proposed')
on conflict (tenant_id, review_id, rule_key) do update
  set title = excluded.title, text = excluded.text, category = excluded.category, method = excluded.method, check_key = excluded.check_key;

-- name: DeleteStaleRequirementProposals :exec
delete from review_requirement_proposals p where p.review_id = $1 and not (p.rule_key = any(sqlc.arg(keys)::text[]))
  and not exists (select 1 from ext_requirement r where r.review_id = p.review_id and r.origin = 'questionnaire' and r.rule_key = p.rule_key);

-- name: UpsertCatalogProposal :exec
insert into review_catalog_proposals (tenant_id, review_id, rule_key, catalog_key, baselines, items)
values (app_tenant(), sqlc.arg(review_id), sqlc.arg(rule_key), sqlc.arg(catalog_key), sqlc.arg(baselines), sqlc.arg(items))
on conflict (tenant_id, review_id, rule_key) do update
  set catalog_key = excluded.catalog_key, baselines = excluded.baselines, items = excluded.items;

-- name: DeleteStaleCatalogProposals :exec
delete from review_catalog_proposals where review_id = $1 and not (rule_key = any(sqlc.arg(keys)::text[]));

-- name: CatalogProposals :many
select rule_key, catalog_key as catalog, baselines, items from review_catalog_proposals
where review_id = $1 order by created_at, rule_key;

-- name: Prescriptions :many
select p.id, p.source, p.rule_key, p.text, p.category, p.status, c.display_name as created_by, p.created_at, d.display_name as decided_by
from review_prescriptions p
left join members c on c.tenant_id = p.tenant_id and c.id = p.created_by
left join members d on d.tenant_id = p.tenant_id and d.id = p.decided_by
where p.review_id = $1 order by p.source desc, p.created_at, p.id;

-- name: RequirementProposals :many
select p.rule_key, p.title, p.text, p.category, p.method, p.check_key as "check", re.ref as requirement
from review_requirement_proposals p
left join ext_requirement x on x.tenant_id = p.tenant_id and x.review_id = p.review_id and x.origin = 'questionnaire' and x.rule_key = p.rule_key
left join elements re on (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = x.element_id
left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
where p.review_id = $1 order by p.created_at, p.rule_key;

-- name: InsertManualPrescription :exec
insert into review_prescriptions (tenant_id, id, review_id, source, text, category, status, created_by, decided_by, decided_at)
values (app_tenant(), sqlc.arg(id), sqlc.arg(review_id), 'manual', sqlc.arg(text), sqlc.arg(category), 'accepted', sqlc.narg(member_id), sqlc.narg(member_id), now());

-- name: UpdatePrescription :execrows
update review_prescriptions set text = coalesce(nullif(trim(sqlc.narg(text)::text), ''), text), category = coalesce(sqlc.narg(category)::text, category),
  status = coalesce(sqlc.narg(status)::text, status), decided_by = sqlc.narg(decided_by), decided_at = now()
where id::text = sqlc.arg(id)::text and review_id = sqlc.arg(review_id);

-- name: DeleteManualPrescription :execrows
delete from review_prescriptions where id::text = sqlc.arg(id)::text and review_id = sqlc.arg(review_id) and source = 'manual';

-- name: PrescriptionCounts :one
select (count(*) filter (where status = 'proposed'))::int as proposed, (count(*) filter (where status = 'accepted'))::int as accepted
from review_prescriptions where review_id = $1;

-- name: AcceptProposedPrescriptions :exec
-- Nessuno le ha accettate una per una: decided_by resta vuoto.
update review_prescriptions set status = 'accepted', decided_at = now() where review_id = $1 and status = 'proposed';

-- name: AcceptedPrescriptionCount :one
select count(*)::int from review_prescriptions where review_id = $1 and status = 'accepted';
