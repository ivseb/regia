-- name: TeamSpaceKey :one
select s.key from org_units t left join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id
where t.id::text = sqlc.arg(team_id)::text and not t.archived;

-- name: TeamSpaceKeyAfterEnsure :one
select s.key from org_units t join spaces s on s.tenant_id = t.tenant_id and s.id = t.space_id where t.id::text = sqlc.arg(team_id)::text;

-- name: SetDue :exec
update elements set due_at = $2 where id = $1;

-- name: InsertWorkLink :exec
insert into problem_links (tenant_id, id, source_kind, source_ref, source_label, application_id, action, target_element_id, target_ref, target_label, created_by)
values (app_tenant(), $1, $2, $3, $4, sqlc.narg(application_id), 'work_item', $5, $6, $7, sqlc.narg(created_by));

-- name: InsertLink :exec
insert into problem_links (tenant_id, id, source_kind, source_ref, source_label, application_id, action, target_ref, target_label, note, created_by)
values (app_tenant(), $1, $2, $3, $4, sqlc.narg(application_id), $5, $6, $7, $8, sqlc.narg(created_by));

-- name: EnsureRelation :exec
insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
values (app_tenant(), $1, $2, 'nasce da', 'ha generato', true) on conflict do nothing;

-- name: Relate :execrows
insert into relations (tenant_id, id, type_id, source_id, target_id, created_by)
select app_tenant(), $1, rt.id, $3, $4, sqlc.narg(created_by) from relation_types rt where rt.key = $2 on conflict do nothing;

-- name: WorkAlreadyLinked :one
select exists (select 1 from problem_links where source_kind = $1 and source_ref = $2 and action = 'work_item' and target_element_id = $3);

-- name: LinkToUnlink :one
select source_kind, source_ref, action, application_id, target_element_id from problem_links where id::text = sqlc.arg(id)::text;

-- name: DeleteLink :exec
delete from problem_links where id::text = sqlc.arg(id)::text;

-- name: LinkStillHeld :one
select exists (select 1 from problem_links where target_element_id::text = sqlc.arg(target)::text and (application_id::text = sqlc.arg(app)::text
  or (source_kind = sqlc.arg(kind) and source_ref = sqlc.arg(ref) and sqlc.arg(app)::text = sqlc.arg(element)::text)));

-- name: DeleteRaisedFrom :exec
delete from relations where source_id::text = sqlc.arg(source)::text and target_id::text = sqlc.arg(target)::text
and type_id in (select id from relation_types where key = sqlc.arg(key));
