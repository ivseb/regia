-- name: DatabaseNow :one
select now() as now;

-- name: CountElementsByPhase :many
select coalesce(o.name, '')::text as phase, count(*) as total
from elements e
join process_versions v on v.tenant_id = e.tenant_id and v.id = e.process_version_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where v.process_id = @process_id::uuid and v.status in ('published', 'superseded') and e.deleted_at is null
group by 1;

-- name: ListTransitionGroups :many
select v.number, coalesce(o.name, '')::text as phase, count(*) as total
from elements e
join process_versions v on v.tenant_id = e.tenant_id and v.id = e.process_version_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where v.process_id = @process_id::uuid and v.status in ('published', 'superseded') and (sqlc.narg(exclude_version_id)::uuid is null or v.id <> sqlc.narg(exclude_version_id)::uuid)
  and e.deleted_at is null
group by 1, 2 order by 1, 2;

-- name: SupersedeScheduledVersions :exec
update process_versions set status = 'superseded' where process_id = @process_id::uuid and status = 'scheduled';

-- name: SupersedePublishedVersions :exec
update process_versions set status = 'superseded', deprecated_at = @deprecated_at
    where process_id = @process_id::uuid and status = 'published';

-- name: SetVersionPublication :exec
update process_versions set status = @status::text, published_at = now(), published_by = sqlc.narg(member_id)::uuid,
    effective_from = @effective_from, effective_to = sqlc.narg(effective_to), transition = sqlc.narg(transition)::jsonb
    where id = @id::uuid;

-- name: ScheduledVersionNumber :one
select number from process_versions where process_id = @process_id::uuid and status = 'scheduled';

-- name: ListDueVersions :many
select v.id, v.process_id, p.type_id, v.number, coalesce(v.effective_from, now()) as effective_from, v.transition
from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
where v.status = 'scheduled' and v.effective_from <= now()
order by v.effective_from
for update of v skip locked;

-- name: PublishVersion :exec
update process_versions set status = 'published' where id = @id::uuid;

-- name: ListTenantsWithDueVersions :many
select distinct tenant_id::text as tenant_id from process_versions where status = 'scheduled' and effective_from <= now();

-- name: LockVersionByNumber :one
select id, status, coalesce(effective_from, now()) as effective_from, effective_to from process_versions
    where process_id = @process_id::uuid and number = @number::int for update;

-- name: SetVersionValidity :exec
update process_versions set effective_from = @effective_from, effective_to = sqlc.narg(effective_to) where id = @id::uuid;

-- name: ListProcessGuides :many
select id, phase, kind, title, target, position from process_guides
    where process_id = @process_id::uuid order by position, created_at;

-- name: GuidePhaseExists :one
select exists (select 1 from process_versions v, jsonb_array_elements(v.definition->'phases') p
    where v.process_id = @process_id::uuid and lower(p->>'name') = lower(@phase::text)) as ok;

-- name: NextGuidePosition :one
select (coalesce(max(position), 0) + 10)::int as next_position from process_guides where process_id = @process_id::uuid;

-- name: InsertGuide :one
insert into process_guides (tenant_id, process_id, phase, kind, title, target, position, created_by)
    values (app_tenant(), @process_id::uuid, sqlc.narg(phase)::text, @kind::text, @title::text, @target::text, @position::int, sqlc.narg(member_id)::uuid)
    returning id;

-- name: UpdateGuide :one
update process_guides set phase = sqlc.narg(phase)::text, kind = @kind::text, title = @title::text, target = @target::text, position = coalesce(sqlc.narg(position)::int, position)
    where process_id = @process_id::uuid and id::text = @guide_id::text returning id, phase, kind, title, target, position;

-- name: DeleteGuide :execrows
delete from process_guides where process_id = @process_id::uuid and id::text = @guide_id::text;

-- name: VersionNoticeRow :one
select p.id, p.key::text as key, p.name, v.number, v.status, v.deprecated_at, v.effective_to
from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
where v.id = @version_id::uuid;

-- name: ProcessIDOfVersion :one
select process_id from process_versions where id = @version_id::uuid;
