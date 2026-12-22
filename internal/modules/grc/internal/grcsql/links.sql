-- name: ManualLinkRefs :many
select (framework_key || ':' || ref)::text from grc_requirement_links where requirement_element_id = sqlc.arg(element_id) order by 1;

-- name: CatalogLinkRefs :many
select r.v::text from ext_requirement x
join requirement_catalogs c on c.tenant_id = x.tenant_id and c.key = x.catalog_key and c.version = x.catalog_version
cross join lateral jsonb_array_elements(c.definition -> 'items') it
cross join lateral jsonb_array_elements_text(coalesce(it -> 'regulatory', '[]'::jsonb)) r(v)
where x.element_id = sqlc.arg(element_id) and x.origin = 'catalog' and it ->> 'key' = x.catalog_item_key;

-- name: IsProjectRequirement :one
select exists (select 1 from ext_requirement where element_id = sqlc.arg(element_id));

-- name: DeleteRequirementLinks :exec
delete from grc_requirement_links where requirement_element_id = sqlc.arg(element_id);

-- name: InsertRequirementLink :exec
insert into grc_requirement_links (tenant_id, requirement_element_id, framework_key, ref, created_by)
values (app_tenant(), sqlc.arg(element_id), sqlc.arg(framework_key), sqlc.arg(ref), sqlc.narg(created_by)) on conflict do nothing;
