-- name: LockAppAccounts :many
-- I conti già noti di un'applicazione, bloccati per l'import.
select id, account_key, email, display_name, status, roles, privileged, last_login_at, member_id
from app_accounts where application_id = sqlc.arg(app_id)::uuid for update;

-- name: MembersByEmail :many
-- Le persone di Regia con una delle email (minuscole) dell'import.
select lower(coalesce(nullif(m.email, ''), a.email))::text as email, m.id from members m left join accounts a on a.id = m.account_id
where m.status <> 'anonymized' and lower(coalesce(nullif(m.email, ''), a.email)) = any(sqlc.arg(emails)::text[]);

-- name: InsertAccountImport :exec
insert into app_account_imports (tenant_id, id, application_id, source, mode, actor_member_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(application_id), sqlc.arg(source), sqlc.arg(mode), sqlc.narg(actor_member_id)::uuid);

-- name: InsertAppAccount :batchexec
insert into app_accounts (tenant_id, id, application_id, account_key, email, display_name, roles, privileged, last_login_at, member_id)
values (app_tenant(), sqlc.arg(id), sqlc.arg(application_id), sqlc.arg(account_key), sqlc.arg(email), sqlc.arg(display_name),
    sqlc.arg(roles)::text[], sqlc.arg(privileged), sqlc.narg(last_login_at), sqlc.narg(member_id)::uuid);

-- name: UpdateAppAccount :batchexec
-- Un conto che ricompare torna attivo; l'ultimo accesso già noto resta se l'import non lo porta.
update app_accounts set account_key = sqlc.arg(account_key), email = sqlc.arg(email), display_name = sqlc.arg(display_name),
    roles = sqlc.arg(roles)::text[], privileged = sqlc.arg(privileged),
    last_login_at = coalesce(sqlc.narg(last_login_at), last_login_at), member_id = sqlc.narg(member_id)::uuid,
    status = 'active', removed_at = null, last_seen_at = now() where id = sqlc.arg(id);

-- name: RemoveAppAccount :batchexec
update app_accounts set status = 'removed', removed_at = now() where id = $1;

-- name: InsertAccountEvent :batchexec
-- Lo storico dei conti: l'import o la voce di revisione a cui l'evento appartiene (uno, l'altro o nessuno dei due).
insert into app_account_events (tenant_id, application_id, account_id, account_key, import_id, item_id, event, roles, actor_member_id)
values (app_tenant(), sqlc.arg(application_id), sqlc.narg(account_id)::uuid, sqlc.arg(account_key), sqlc.narg(import_id)::uuid,
    sqlc.narg(item_id)::uuid, sqlc.arg(event), sqlc.arg(roles)::text[], sqlc.narg(actor_member_id)::uuid);

-- name: InsertRevokeDoneEvent :exec
-- La chiave del conto si legge qui: se il conto non c'è più resta vuota.
insert into app_account_events (tenant_id, application_id, account_id, account_key, item_id, event, roles, actor_member_id, note)
select app_tenant(), sqlc.arg(application_id)::uuid, sqlc.narg(account_id)::uuid,
    coalesce((select account_key from app_accounts where id = sqlc.narg(account_id)::uuid), ''), sqlc.arg(item_id)::uuid, 'revoke_done',
    sqlc.arg(roles)::text[], sqlc.narg(actor_member_id)::uuid, sqlc.arg(note);

-- name: VerifyRequestedRevocations :many
-- Le revoche richieste all'applicazione risultano verificate se il conto non c'è più o non ha più quel ruolo.
update access_review_items i set outcome = 'app_verified', outcome_code = 'import', outcome_at = now(), outcome_by = sqlc.narg(actor_member_id)::uuid
from app_accounts x
where i.outcome = 'app_requested' and i.application_id = sqlc.arg(app_id)::uuid and x.id = i.account_id
  and (x.status = 'removed' or (i.app_role <> '' and not (i.app_role = any(x.roles))))
returning i.id as item_id, x.id as account_id, x.account_key, i.app_role;

-- name: SetImportCounts :exec
update app_account_imports set counts = sqlc.arg(counts)::jsonb where id = sqlc.arg(id);
