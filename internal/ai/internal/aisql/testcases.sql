-- name: SupersedeTestCaseProposals :exec
update test_case_ai_proposals set status = 'superseded', decided_at = now()
where story_id = $1 and created_by = $2 and status = 'proposed';

-- name: StoryLinks :many
select case when r.source_id = sqlc.arg(story_id) then r.target_id else r.source_id end::text as id, rt.key, (r.source_id <> sqlc.arg(story_id))::boolean as inward
from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
where r.source_id = sqlc.arg(story_id) or r.target_id = sqlc.arg(story_id) order by r.created_at limit 300;

-- name: TestCaseSteps :one
select coalesce(steps, '[]')::jsonb as steps from ext_test_case where element_id = $1;

-- name: InsertTestCaseProposal :one
insert into test_case_ai_proposals (tenant_id, story_id, position, title, preconditions, steps, reason, confidence, origin, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9) returning id::text as id, status, created_at;

-- name: OpenTestCaseProposals :many
select id::text as id, title, preconditions, steps, reason, confidence, status, origin, case_id, coalesce(error, '')::text as error, created_at
from test_case_ai_proposals where story_id = $1 and created_by = $2 and status = 'proposed' order by created_at, position;

-- name: TestCaseProposalsByIDs :many
select id::text as id, title, preconditions, steps, reason, confidence, status, origin, case_id, coalesce(error, '')::text as error, created_at
from test_case_ai_proposals where story_id = sqlc.arg(story_id) and created_by = sqlc.arg(member_id) and status = 'proposed' and id::text = any(sqlc.arg(ids)::text[])
order by created_at, position;

-- name: DecideTestCaseProposal :exec
update test_case_ai_proposals set status = sqlc.arg(status), case_id = sqlc.narg(case_id), error = sqlc.narg(error), decided_at = now()
where id = sqlc.arg(id) and created_by = sqlc.arg(member_id) and status = 'proposed';

-- name: SupersedeMCPTestCaseProposals :execrows
update test_case_ai_proposals set status = 'superseded', decided_at = now()
where story_id = $1 and created_by = $2 and status = 'proposed' and origin = 'mcp';
