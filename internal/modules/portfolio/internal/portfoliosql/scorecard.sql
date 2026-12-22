-- name: ScorecardKeys :many
select distinct key from scorecards order by key;

-- name: ScorecardVersionsByKey :many
select s.id::text as id, s.key, s.version, s.status, t.key as type_key, s.notes, s.created_at, s.published_at, pm.display_name as published_by,
       (select count(*) from scorecard_results r where r.tenant_id = s.tenant_id and r.scorecard_id = s.id) as results,
       s.name, s.description, s.method, s.scorer_roles, s.criteria
from scorecards s
left join element_types t on t.tenant_id = s.tenant_id and t.id = s.type_id
left join members pm on pm.tenant_id = s.tenant_id and pm.id = s.published_by
where s.key = sqlc.arg(key)::text order by s.version desc;

-- name: ScorecardVersionByID :one
select s.id::text as id, s.key, s.version, s.status, t.key as type_key, s.notes, s.created_at, s.published_at, pm.display_name as published_by,
       (select count(*) from scorecard_results r where r.tenant_id = s.tenant_id and r.scorecard_id = s.id) as results,
       s.name, s.description, s.method, s.scorer_roles, s.criteria
from scorecards s
left join element_types t on t.tenant_id = s.tenant_id and t.id = s.type_id
left join members pm on pm.tenant_id = s.tenant_id and pm.id = s.published_by
where s.id = sqlc.arg(id)::uuid;

-- name: PublishedScorecardForType :one
select s.id::text as id, s.key, s.version, s.status, t.key as type_key, s.notes, s.created_at, s.published_at, pm.display_name as published_by,
       (select count(*) from scorecard_results r where r.tenant_id = s.tenant_id and r.scorecard_id = s.id) as results,
       s.name, s.description, s.method, s.scorer_roles, s.criteria
from scorecards s
left join element_types t on t.tenant_id = s.tenant_id and t.id = s.type_id
left join members pm on pm.tenant_id = s.tenant_id and pm.id = s.published_by
where s.status = 'published' and (s.type_id = sqlc.arg(type_id)::uuid or s.type_id is null)
order by s.type_id nulls last, s.key limit 1;

-- name: ScorecardTypeAndMaxVersion :one
select case when true then (select s2.type_id::text from scorecards s2 where s2.key = sqlc.arg(key)::text order by s2.version desc limit 1) end as type_id,
       coalesce(max(s.version), 0)::int as max_version
from scorecards s where s.key = sqlc.arg(key)::text;

-- name: UpdateScorecardDraft :execrows
update scorecards set name = sqlc.arg(name)::text, description = sqlc.arg(description)::text, method = sqlc.arg(method)::text,
	scorer_roles = sqlc.arg(scorer_roles)::text[], criteria = sqlc.arg(criteria)::jsonb, notes = sqlc.arg(notes)::text
where key = sqlc.arg(key)::text and status = 'draft';

-- name: InsertScorecardDraft :exec
insert into scorecards (tenant_id, id, key, version, status, type_id, name, description, method, scorer_roles, criteria, notes, created_by)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key)::text, sqlc.arg(version)::int, 'draft', sqlc.narg(type_id)::uuid, sqlc.arg(name)::text,
	sqlc.arg(description)::text, sqlc.arg(method)::text, sqlc.arg(scorer_roles)::text[], sqlc.arg(criteria)::jsonb, sqlc.arg(notes)::text, sqlc.narg(created_by)::uuid);

-- name: DeleteScorecardDraft :execrows
delete from scorecards where key = sqlc.arg(key)::text and status = 'draft';

-- name: LockScorecardDraft :one
select id::text as id, version from scorecards where key = sqlc.arg(key)::text and status = 'draft' for update;

-- name: SupersedePublishedScorecard :exec
update scorecards set status = 'superseded' where key = sqlc.arg(key)::text and status = 'published';

-- name: SetScorecardNotes :exec
update scorecards set notes = sqlc.arg(notes)::text where id = sqlc.arg(id)::uuid;

-- name: PublishScorecardDraft :exec
update scorecards set status = 'published', published_by = sqlc.narg(published_by)::uuid, published_at = now() where id = sqlc.arg(id)::uuid;

-- name: DemandExists :one
select exists (select 1 from ext_demand where element_id = sqlc.arg(element_id)::uuid);

-- name: DemandScore :one
select score from ext_demand where element_id = sqlc.arg(element_id)::uuid;

-- name: LockDemand :exec
select 1 from ext_demand where element_id = sqlc.arg(element_id)::uuid for update;

-- name: ScoreResults :many
select r.id::text as id, s.version, s.id::text as version_id, r."values" as vote_values, r.total, r.comment, m.display_name as scored_by, r.scored_at
from scorecard_results r
join scorecards s on s.tenant_id = r.tenant_id and s.id = r.scorecard_id
left join members m on m.tenant_id = r.tenant_id and m.id = r.scored_by
where r.element_id = sqlc.arg(element_id)::uuid order by r.scored_at desc, r.id limit 50;

-- name: InsertScoreResult :one
insert into scorecard_results (tenant_id, id, element_id, scorecard_id, "values", total, comment, scored_by)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(element_id)::uuid, sqlc.arg(scorecard_id)::uuid, sqlc.arg(vote_values)::jsonb, sqlc.arg(total),
	sqlc.arg(comment)::text, sqlc.narg(scored_by)::uuid)
returning scored_at;

-- name: SetDemandScore :exec
update ext_demand set score = sqlc.arg(score), score_scorecard_id = sqlc.arg(scorecard_id)::uuid, scored_at = sqlc.arg(scored_at)::pg_catalog.timestamptz
where element_id = sqlc.arg(element_id)::uuid;

-- name: MemberDisplayName :one
select display_name from members where id = sqlc.arg(id)::uuid;
