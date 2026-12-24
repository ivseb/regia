-- name: ListProcessVersions :many
select v.id, v.number, v.status, v.notes, v.created_at, cm.display_name as created_by, v.published_at, pm.display_name as published_by,
       (select count(*) from elements e where e.process_version_id = v.id and e.deleted_at is null) as elements,
       v.effective_from, v.effective_to, v.deprecated_at, v.transition
from process_versions v
left join members cm on cm.tenant_id = v.tenant_id and cm.id = v.created_by
left join members pm on pm.tenant_id = v.tenant_id and pm.id = v.published_by
where v.process_id = @process_id::uuid order by v.number desc;

-- name: ProcessVersionIDByNumber :one
select id from process_versions where process_id = @process_id::uuid and number = @number::int;

-- name: PublishedVersionOfProcess :one
select id, number from process_versions where process_id = @process_id::uuid and status = 'published';

-- name: ProcessVersionByNumberNotDraft :one
select id, number from process_versions where process_id = @process_id::uuid and number = @number::int and status <> 'draft';

-- name: ProcessVersionStatus :one
select status from process_versions where process_id = @process_id::uuid and number = @number::int;

-- name: DraftVersionNumber :one
select number from process_versions where process_id = @process_id::uuid and status = 'draft';

-- name: DraftVersion :one
select id, number, definition from process_versions where process_id = @process_id::uuid and status = 'draft';

-- name: UpdateDraftDefinition :execrows
update process_versions set definition = @definition::jsonb, notes = @notes::text, created_by = sqlc.narg(created_by)::uuid, created_at = now()
where process_id = @process_id::uuid and status = 'draft';

-- name: InsertDraftVersion :exec
insert into process_versions (tenant_id, id, process_id, number, status, definition, notes, created_by)
values (app_tenant(), @id::uuid, @process_id::uuid, (select coalesce(max(number), 0) + 1 from process_versions where process_id = @process_id::uuid), 'draft', @definition::jsonb, @notes::text, sqlc.narg(created_by)::uuid);

-- name: DeleteDraftVersion :execrows
delete from process_versions where process_id = @process_id::uuid and status = 'draft';

-- name: VersionNotes :one
select notes from process_versions where id = @id::uuid;

-- name: SetVersionNotes :exec
update process_versions set notes = @notes::text where id = @id::uuid;

-- name: VersionDefinition :one
select definition, status <> 'draft' and current_setting('transaction_read_only')::boolean as cacheable
from process_versions where id = @id::uuid;

-- name: PublishedDefinitionsOfType :many
select v.definition from process_versions v
join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
where p.type_id = @type_id::uuid and v.status = 'published';

-- name: SetElementProcessVersion :exec
update elements set process_version_id = @version_id::uuid where id = @id::uuid;

-- name: SetElementProcess :exec
update elements set process_version_id = @version_id::uuid, state_id = @state_id::uuid where id = @id::uuid;

-- name: CountPublishedElementsInPhase :one
select count(*) from elements e join process_versions v on v.id = e.process_version_id
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where v.process_id = @process_id::uuid and v.status = 'published' and lower(o.name) = lower(@phase::text);

-- name: CountPublishedElementsInPhases :one
select count(*) from elements e join process_versions v on v.id = e.process_version_id
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where v.process_id = @process_id::uuid and v.status = 'published' and lower(o.name) = any(@phases::text[]);

-- name: MigrationGroups :many
select v.number, coalesce(o.name, '')::text as phase, count(*) as total
from elements e
join process_versions v on v.tenant_id = e.tenant_id and v.id = e.process_version_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where v.process_id = @process_id::uuid and v.id <> @to_id::uuid and e.deleted_at is null
  and (coalesce(cardinality(@from_versions::int[]), 0) = 0 or v.number = any(@from_versions::int[]))
group by 1, 2 order by 1, 2;

-- name: RecordMigrationActivity :exec
insert into activities (tenant_id, element_id, actor_id, kind, field_key, added, removed)
select e.tenant_id, e.id, sqlc.narg(actor_id)::uuid, 'process', 'migration',
       jsonb_build_object('version', @to_version::int, 'state', @to_state::text),
       jsonb_build_object('version', @from_version::int, 'state', @from_phase::text)
from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.process_version_id = @from_id::uuid and e.deleted_at is null and coalesce(o.name, '') = @from_phase::text;

-- name: MoveElementsToVersion :exec
update elements e set process_version_id = @to_id::uuid, state_id = @state_id::uuid, version = e.version + 1
from options o
where e.process_version_id = @from_id::uuid and e.deleted_at is null and o.tenant_id = e.tenant_id and o.id = e.state_id and o.name = @from_phase::text;

-- name: LastVariantActivity :one
select a.added->>'wanted' as wanted, a.added->>'phase' as phase, a.added->>'reason' as reason,
       to_char(a.created_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') as at
from activities a where a.element_id = @element_id::uuid and a.kind = 'process' and a.field_key in ('variant_blocked', 'variant', 'migration')
order by a.created_at desc, a.id desc limit 1;

-- name: LastVariantActivityKey :one
select a.field_key from activities a where a.element_id = @element_id::uuid and a.kind = 'process' and a.field_key in ('variant_blocked', 'variant', 'migration')
order by a.created_at desc, a.id desc limit 1;

-- name: PreviousPhaseName :one
select coalesce(removed->>'name', '')::text from activities
where element_id = @element_id::uuid and kind = 'state' and lower(added->>'name') = lower(@current::text)
order by created_at desc, id desc limit 1;

-- name: PreviousPhaseNameByTime :one
select coalesce(a.removed->>'name', '')::text from activities a
where a.element_id = @element_id::uuid and a.kind = 'state' and lower(a.added->>'name') = lower(@current::text)
order by a.created_at desc limit 1;

-- name: AllVersionDefinitions :many
select definition from process_versions where process_id = @process_id::uuid;
