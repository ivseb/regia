-- name: YieldSince :one
select now() - make_interval(days => sqlc.arg(days)::int) as since;

-- name: YieldAssistant :many
select coalesce(nullif(feature, ''), 'assistant')::text as feature, count(*)::int8 as created, (count(*) filter (where status = 'applied'))::int8 as accepted, -1::int8 as edited,
	(count(*) filter (where status = 'rejected'))::int8 as discarded, (count(*) filter (where status = 'pending'))::int8 as pending, (count(*) filter (where status = 'failed'))::int8 as failed, ''::text as origin
from ai_proposals where created_at >= sqlc.arg(since) group by 1;

-- name: YieldQuestionnaires :many
select sqlc.arg(feature)::text as feature, count(*)::int8 as created, (count(*) filter (where status in ('accepted','edited')))::int8 as accepted, (count(*) filter (where status = 'edited'))::int8 as edited,
	(count(*) filter (where status = 'discarded'))::int8 as discarded, (count(*) filter (where status = 'proposed'))::int8 as pending, 0::int8 as failed, ''::text as origin
from questionnaire_ai_proposals where created_at >= sqlc.arg(since) and status <> 'superseded' having count(*) > 0;

-- name: YieldTestCases :many
select sqlc.arg(feature)::text as feature, count(*)::int8 as created, (count(*) filter (where status in ('accepted','edited')))::int8 as accepted, (count(*) filter (where status = 'edited'))::int8 as edited,
	(count(*) filter (where status = 'discarded'))::int8 as discarded, (count(*) filter (where status = 'proposed'))::int8 as pending, (count(*) filter (where status = 'failed'))::int8 as failed, origin::text as origin
from test_case_ai_proposals where created_at >= sqlc.arg(since) and status <> 'superseded' group by origin;

-- name: YieldImpacts :many
select sqlc.arg(feature)::text as feature, count(*)::int8 as created, (count(*) filter (where status in ('accepted','edited')))::int8 as accepted, (count(*) filter (where status = 'edited'))::int8 as edited,
	(count(*) filter (where status = 'discarded'))::int8 as discarded, (count(*) filter (where status = 'proposed'))::int8 as pending, (count(*) filter (where status = 'failed'))::int8 as failed, origin::text as origin
from impact_ai_proposals where created_at >= sqlc.arg(since) and status <> 'superseded' group by origin;

-- name: YieldStories :many
select sqlc.arg(feature)::text as feature, count(*)::int8 as created, (count(*) filter (where status in ('accepted','edited')))::int8 as accepted, (count(*) filter (where status = 'edited'))::int8 as edited,
	(count(*) filter (where status = 'discarded'))::int8 as discarded, (count(*) filter (where status = 'proposed'))::int8 as pending, (count(*) filter (where status = 'failed'))::int8 as failed, origin::text as origin
from story_ai_proposals where created_at >= sqlc.arg(since) and status <> 'superseded' group by origin;

-- name: YieldRegression :many
select sqlc.arg(feature)::text as feature, count(*)::int8 as created, (count(*) filter (where status = 'accepted'))::int8 as accepted, -1::int8 as edited,
	(count(*) filter (where status = 'discarded'))::int8 as discarded, (count(*) filter (where status = 'proposed'))::int8 as pending, (count(*) filter (where status = 'failed'))::int8 as failed, ''::text as origin
from test_regression_proposals where created_at >= sqlc.arg(since) and ai and status <> 'superseded' having count(*) > 0;

-- name: YieldDecisions :many
select feature::text as feature, count(*)::int8 as created, (count(*) filter (where outcome = 'accepted_by_user'))::int8 as accepted, -1::int8 as edited,
	(count(*) filter (where outcome = 'rejected_by_user'))::int8 as discarded, -1::int8 as pending, (count(*) filter (where outcome = 'error'))::int8 as failed, ''::text as origin
from ai_calls where created_at >= sqlc.arg(since) and provider = 'regia' and model like 'proposal:%' and feature = any(sqlc.arg(features)::text[]) group by 1;

-- name: YieldCosts :many
select feature, (count(*) filter (where provider <> 'regia'))::int8 as calls, coalesce(sum(cost_usd), 0)::float8 as cost_usd
from ai_calls where created_at >= sqlc.arg(since) group by 1;
