-- name: Keys :many
select k.id::text as id, k.hint, k.created_at, k.expires_at, k.last_used_at, m.display_name as created_by
from pipeline_keys k join members m on m.tenant_id = k.tenant_id and m.id = k.created_by
where k.application_id::text = sqlc.arg(application)::text and k.revoked_at is null order by k.created_at desc;

-- name: LiveKeys :one
select count(*)::int from pipeline_keys where application_id::text = sqlc.arg(application)::text and revoked_at is null and expires_at > now();

-- name: KeyInsert :exec
insert into pipeline_keys (id, application_id, token_hash, hint, created_by, expires_at)
values (sqlc.arg(id), sqlc.arg(application)::uuid, sqlc.arg(hash), sqlc.arg(hint), sqlc.arg(member)::uuid, sqlc.arg(expires_at));

-- name: KeyApplication :one
select application_id::text as application_id, hint from pipeline_keys where id::text = sqlc.arg(id)::text and revoked_at is null for update;

-- name: KeyRevoke :exec
update pipeline_keys set revoked_at = now(), revoked_by = sqlc.arg(member)::uuid where id::text = sqlc.arg(id)::text;

-- name: TakeKeyNotices :many
-- Le chiavi che scadono entro days giorni, o appena scadute, di cui non si è ancora detto. Se per la stessa applicazione
-- ce n'è una più nuova, quella vecchia può scadere in silenzio.
with due as (
  select k.id, k.expires_at <= now() as ended from pipeline_keys k
  where k.revoked_at is null and k.expires_at < now() + make_interval(days => sqlc.arg(days)::int)
    and case when k.expires_at <= now() then k.expiry_notice <> 'ended' else k.expiry_notice = '' end
    and not exists (select 1 from pipeline_keys n where n.tenant_id = k.tenant_id and n.application_id = k.application_id and n.revoked_at is null and n.expires_at > k.expires_at)
  for update
)
update pipeline_keys k set expiry_notice = case when due.ended then 'ended' else 'soon' end from due where k.id = due.id
returning k.application_id::text as application_id, k.expires_at, due.ended::boolean as ended, k.created_by::text as created_by;

-- name: ServiceOwner :many
select coalesce(application_element_id::text, '')::text as application_id from services where lower(name) = lower(sqlc.arg(name)::text);
