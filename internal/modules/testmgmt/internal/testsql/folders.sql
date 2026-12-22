-- name: ListCaseSpaces :many
select sp.id::text as id, sp.key, sp.name,
			(select count(*) from elements e join element_types ct on ct.tenant_id = e.tenant_id and ct.id = e.type_id
			 where e.tenant_id = sp.tenant_id and e.space_id = sp.id and ct.key = sqlc.arg(case_type)::text and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.number is not null) as cases
		from spaces sp
		where not sp.archived and ((select scope_focus()) is null or (select scope_focus()->'ids') ? sp.id::text
          or exists(select from elements e where e.space_id=sp.id and e.deleted_at is null))
        and exists (select 1 from space_types st join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
			where st.space_id = sp.id and (t.key = sqlc.arg(case_type)::text or (t.key = 'story' and sp.kind = 'project')))
		order by sp.name, sp.key;

-- name: FindSpace :one
select id, key, name from spaces where key = upper(sqlc.arg(ref)::text) or id::text = sqlc.arg(ref)::text;

-- name: SpaceKind :one
select kind from spaces where id = $1;

-- name: SpaceHasCaseType :one
select exists (select 1 from space_types st join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
		where st.space_id = $1 and t.key = $2);

-- name: AddCaseTypeToSpace :exec
insert into space_types (tenant_id, space_id, type_id) select app_tenant(), sqlc.arg(space_id)::uuid, id from element_types where key = sqlc.arg(case_type)::text
		on conflict do nothing;

-- name: ListFolders :many
select f.id, f.parent_id, f.name, f.position,
			(select count(*) from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
			 where x.folder_id = f.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))) as cases
		from test_folders f where f.space_id = $1 order by f.position, lower(f.name);

-- name: FolderSpace :one
select space_id from test_folders where id::text = $1;

-- name: FolderAncestry :one
with recursive up as (
			select id, parent_id, 1 as d from test_folders where id = sqlc.arg(parent_id)::uuid
			union all select f.id, f.parent_id, up.d + 1 from test_folders f join up on f.id = up.parent_id where up.d < 50)
		select coalesce(bool_or(id::text = sqlc.arg(self)::text), false)::bool as is_loop, coalesce(max(d), 0)::int as depth from up;

-- name: NextFolderPosition :one
select coalesce(max(position) + 1, 0)::int from test_folders where space_id = $1 and parent_id is not distinct from sqlc.narg(parent_id)::uuid;

-- name: InsertFolder :one
insert into test_folders (tenant_id, space_id, parent_id, name, position) values (app_tenant(), $1, sqlc.narg(parent_id)::uuid, $2, $3) returning id;

-- name: GetFolder :one
select id, parent_id, name, position from test_folders where id = $1;

-- name: UpdateFolder :exec
update test_folders set name = $2, parent_id = sqlc.narg(parent_id)::uuid, position = $3, updated_at = now() where id = $1;

-- name: FolderIsBusy :one
select (exists (select 1 from test_folders where parent_id = sqlc.arg(id)::uuid)
		or exists (select 1 from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id where x.folder_id = sqlc.arg(id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))))::bool;

-- name: DeleteFolder :exec
delete from test_folders where id = $1;
