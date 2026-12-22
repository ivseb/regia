-- name: ServiceIDByName :one
select id from services where lower(name) = lower(sqlc.arg(name));
