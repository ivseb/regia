-- name: RenameTaskType :execrows
update element_types set name = 'Attività', plural_name = 'Attività',
labels = labels || jsonb_build_object('en', jsonb_build_object('name', 'Task', 'plural', 'Tasks')), updated_at = now()
where key = 'task' and name in ('Task', 'Attività') and (name = 'Task' or not (labels ? 'en'));

-- name: BugTypeName :one
select name from element_types where key = 'bug';

-- name: IdeaTypeArchivedAt :one
select archived_at from element_types where key = 'idea';

-- name: RestoreIdeaType :exec
update element_types set archived_at = null, updated_at = now() where key = 'idea';

-- name: LabelIdeaEnglish :exec
update element_types set labels = labels || jsonb_build_object('en', jsonb_build_object('name', 'Idea', 'plural', 'Ideas'))
where key = 'idea' and not (labels ? 'en');

-- name: RemoveTypeFields :execrows
delete from type_fields tf using element_types t, field_defs f
where tf.type_id = t.id and tf.field_id = f.id and t.key = any(sqlc.arg(type_keys)::text[]) and f.key = any(sqlc.arg(field_keys)::text[]);

-- name: FieldName :one
select name from field_defs where key = sqlc.arg(key);

-- name: RetiredTypes :many
select key, name, (archived_at is not null)::boolean as archived,
not exists (select 1 from elements e where e.type_id = element_types.id and e.deleted_at is null) as empty
from element_types where key = any(sqlc.arg(keys)::text[]);

-- name: ArchiveType :exec
update element_types set archived_at = coalesce(archived_at, now()), updated_at = now() where key = sqlc.arg(key);

-- name: FirstProcessKey :one
select pd.key from process_definitions pd join element_types t on t.tenant_id = pd.tenant_id and t.id = pd.type_id
where t.key = sqlc.arg(type_key) and not pd.archived order by pd.priority, pd.key limit 1;

-- name: ArchiveUnusedPhases :exec
update options o set archived = true from element_types t
where t.key = sqlc.arg(type_key) and o.option_set_id = t.state_set_id and not o.archived and not (o.name = any(sqlc.arg(keep_names)::text[]))
and not exists (select 1 from elements e where e.state_id = o.id);

-- name: SpaceKeyUsed :one
select exists (select 1 from spaces where key = sqlc.arg(key));

-- name: FindTeamByName :one
select t.id, t.space_id, s.key as space_key from org_units t left join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id
where t.kind = 'team' and lower(t.name) = lower(sqlc.arg(name)) and not t.archived;

-- name: AddTeamMember :exec
insert into unit_members (tenant_id, unit_id, member_id) values (app_tenant(), sqlc.arg(team_id)::uuid, sqlc.arg(member_id)::uuid) on conflict do nothing;

-- name: AddSpaceTypes :exec
insert into space_types (tenant_id, space_id, type_id)
select app_tenant(), sqlc.arg(space_id)::uuid, id from element_types where key = any(sqlc.arg(type_keys)::text[]) on conflict do nothing;

-- name: UpsertBoardView :exec
insert into views (tenant_id, id, name, kind, settings, space_id, shared, system_key)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(name), 'board', sqlc.arg(settings)::jsonb, sqlc.arg(space_id)::uuid, true, sqlc.arg(system_key))
on conflict (tenant_id, system_key) where system_key is not null do update set settings = excluded.settings, updated_at = now();
