-- name: ApplicationByCode :one
select element_id from ext_application where lower(code) = lower(sqlc.arg(code)::text);

-- name: ApplicationsByName :many
select e.id from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and lower(e.title) = lower(sqlc.arg(name)::text) limit 2;
