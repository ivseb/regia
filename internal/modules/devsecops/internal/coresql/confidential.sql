-- name: HiddenApplications :many
select e.id::text from elements e
where e.id = any(sqlc.arg(ids)::uuid[]) and e.confidential_root_id is not null and not conf_viewer_ok(e.confidential_root_id);

-- name: HiddenServices :many
select s.id::text from services s join elements e on e.tenant_id = s.tenant_id and e.id = s.application_element_id
where s.id = any(sqlc.arg(ids)::uuid[]) and e.confidential_root_id is not null and not conf_viewer_ok(e.confidential_root_id);
