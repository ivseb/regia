-- name: StoredModules :many
select module, enabled from tenant_modules;
