-- name: StoryTypeFieldKeys :many
select f.key from type_fields tf
join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id and not f.archived
join element_types et on et.tenant_id = tf.tenant_id and et.id = tf.type_id and et.key = 'story'
where tf.space_id is null and f.key = any(sqlc.arg(keys)::text[]);

-- name: SupersedeStoryProposals :exec
update story_ai_proposals set status = 'superseded', decided_at = now()
where epic_id = $1 and created_by = $2 and status = 'proposed';

-- name: ImpactOrigin :one
select request_id, application_id, coalesce(change_kind, '')::text as change_kind from ext_impact where element_id = $1;

-- name: WorkPackageOrigin :one
select project_id, application_id, impact_id from ext_work_package where element_id = $1;

-- name: ImpactRequestID :one
select request_id from ext_impact where element_id = $1;

-- name: ElementLinksOfEpic :many
select case when r.source_id = sqlc.arg(epic_id) then r.target_id else r.source_id end::text as id
from relations r join elements a on a.tenant_id = r.tenant_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
	and a.id = case when r.source_id = sqlc.arg(epic_id) then r.target_id else r.source_id end
join element_types t on t.tenant_id = a.tenant_id and t.id = a.type_id and t.key = 'application'
where r.source_id = sqlc.arg(epic_id) or r.target_id = sqlc.arg(epic_id) order by r.created_at limit 50;

-- name: ApplicationCode :one
select code from ext_application where element_id = $1;

-- name: StoriesUnderEpic :many
select e.id::text as id from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'story'
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.parent_id = sqlc.arg(parent_id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and coalesce(o.category, '') <> 'cancelled'
order by e.number limit sqlc.arg(max_rows);

-- name: OpenStoryProposals :many
select id::text as id, title, description, criteria, points, reason, confidence, status, origin, story_id, coalesce(error, '')::text as error, created_at
from story_ai_proposals where epic_id = $1 and created_by = $2 and status = 'proposed' order by created_at, position;

-- name: InsertStoryProposal :one
insert into story_ai_proposals (tenant_id, epic_id, position, title, description, criteria, points, reason, confidence, origin, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10) returning id::text as id, status, created_at;

-- name: DecideStoryProposal :exec
update story_ai_proposals set status = sqlc.arg(status), story_id = sqlc.narg(story_id), error = sqlc.narg(error), decided_at = now()
where id = sqlc.arg(id) and created_by = sqlc.arg(member_id) and status = 'proposed';

-- name: SupersedeMCPStoryProposals :execrows
update story_ai_proposals set status = 'superseded', decided_at = now()
where epic_id = $1 and created_by = $2 and status = 'proposed' and origin = 'mcp';
