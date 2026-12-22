-- name: SetPageBody :exec
update elements set body = sqlc.arg(body)::jsonb, rank = sqlc.arg(rank)::text, state_id = null where id = sqlc.arg(id)::uuid;


-- name: InsertPageExtension :exec
insert into kb_pages (tenant_id, element_id, version, template_key, controlled, review_months)
values (app_tenant(), sqlc.arg(page_id)::uuid, 1, sqlc.narg(template_key)::text, sqlc.arg(controlled)::bool, sqlc.narg(review_months)::int);


-- name: InsertPageVersion :exec
insert into page_versions (tenant_id, element_id, version, title, body, author_id, note)
values (app_tenant(), sqlc.arg(page_id)::uuid, sqlc.arg(version)::int, sqlc.arg(title)::text, sqlc.arg(body)::jsonb, sqlc.narg(author_id)::uuid, sqlc.arg(note)::text);


-- name: SavePageElement :exec
update elements set title = sqlc.arg(title)::text, body = sqlc.arg(body)::jsonb, body_text = sqlc.arg(body_text)::text, version = version + 1,
	updated_by = sqlc.narg(updated_by)::uuid
where id = sqlc.arg(id)::uuid;


-- name: SetPageVersion :exec
update kb_pages set version = sqlc.arg(version)::int where element_id = sqlc.arg(page_id)::uuid;


-- name: DeletePageRefs :exec
delete from kb_refs where page_id = sqlc.arg(page_id)::uuid;


-- name: InsertPageRefs :exec
insert into kb_refs (tenant_id, page_id, target_id)
select app_tenant(), sqlc.arg(page_id)::uuid, e.id from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.id = any (array(select element_ref_id(x) from unnest(sqlc.arg(keys)::text[]) x)) and e.id <> sqlc.arg(page_id)::uuid and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
on conflict do nothing;

