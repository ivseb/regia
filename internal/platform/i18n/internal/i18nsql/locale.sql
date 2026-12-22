-- name: MemberLocale :one
select locale from members where id = sqlc.arg(id);

-- name: TenantLocale :one
select locale from tenant_language;
