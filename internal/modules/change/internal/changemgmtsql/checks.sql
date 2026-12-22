-- name: CountVerifications :one
select count(*) from change_verifications where change_id = $1;

-- name: VerificationTemplate :one
select coalesce(verification_template, '{}')::text[] as template from change_settings;

-- name: InsertVerification :exec
insert into change_verifications (tenant_id, id, change_id, ordinal, item) values (app_tenant(), $1, $2, $3, $4);

-- name: ElementByNumber :one
select element_id from changes where kind = 'change' and (number = upper(sqlc.arg(ref)::text) or upper(sqlc.arg(ref)::text) = any(aliases)) limit 1;

-- name: VerificationRows :many
select v.id::text as id, v.ordinal, v.item, v.outcome, v.note, m.display_name as by, v.decided_at as at
from change_verifications v left join members m on m.tenant_id = v.tenant_id and m.id = v.decided_by
where v.change_id = $1 order by v.ordinal;

-- name: AddVerification :exec
insert into change_verifications (tenant_id, id, change_id, ordinal, item, outcome, note, decided_by, decided_at)
select app_tenant(), sqlc.arg(id), sqlc.arg(change_id), coalesce(max(ordinal), 0) + 1, sqlc.arg(item), sqlc.arg(outcome)::text, sqlc.arg(note),
       case when sqlc.arg(outcome)::text = 'todo' then null else sqlc.narg(decided_by)::uuid end,
       case when sqlc.arg(outcome)::text = 'todo' then null else now() end
from change_verifications where change_id = sqlc.arg(change_id);

-- name: RemoveVerification :execrows
delete from change_verifications where id::text = sqlc.arg(id)::text and change_id = sqlc.arg(change_id) and outcome = 'todo';

-- name: DecideVerification :execrows
update change_verifications set
    outcome = coalesce(sqlc.narg(outcome)::text, outcome),
    note = coalesce(sqlc.narg(note)::text, note),
    decided_by = case when coalesce(sqlc.narg(outcome)::text, outcome) = 'todo' then null else coalesce(sqlc.narg(decided_by)::uuid, decided_by) end,
    decided_at = case when coalesce(sqlc.narg(outcome)::text, outcome) = 'todo' then null else case when sqlc.narg(outcome)::text is not null then now() else coalesce(decided_at, now()) end end
where id::text = sqlc.arg(id)::text and change_id = sqlc.arg(change_id);

-- name: VerificationTemplateForSettings :one
select coalesce(verification_template, '{}')::text[] as template from change_settings;

-- name: SetVerificationTemplate :exec
update change_settings set verification_template = $1, updated_at = now();

-- name: CurrentTenant :one
select app_tenant()::text;

-- name: VerificationCounts :one
select (count(*) filter (where outcome = 'todo'))::bigint as open, (count(*) filter (where outcome = 'ko'))::bigint as failed
from change_verifications where change_id = $1;

-- name: ProductionAt :one
select case when true then (select max(d.started_at) from deployments_live d
    join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
    where d.change_id = $1 and e.is_production and d.status = 'succeeded') end as at;
