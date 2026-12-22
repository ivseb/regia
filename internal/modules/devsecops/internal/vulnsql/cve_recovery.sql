-- name: CVEGapHead :one
select started_at::pg_catalog.timestamptz as started_at, resumed_at::pg_catalog.timestamptz as resumed_at, checked_at, coalesce(checked_by::text, '')::text as checked_by,
  coalesce(evidence, '')::text as evidence, reconciliation
from cve_interruptions where id::text = sqlc.arg(id) and resumed_at is not null;

-- name: CVEGapHeadForUpdate :one
select started_at::pg_catalog.timestamptz as started_at, resumed_at::pg_catalog.timestamptz as resumed_at, checked_at, coalesce(checked_by::text, '')::text as checked_by,
  coalesce(evidence, '')::text as evidence, reconciliation
from cve_interruptions where id::text = sqlc.arg(id) and resumed_at is not null for update;

-- name: CVEGapSources :many
with sources as (
  select distinct service_id, source, kind from cve_receipts
  where received_at < sqlc.arg(started)::pg_catalog.timestamptz or (received_at >= sqlc.arg(resumed)::pg_catalog.timestamptz and occurred_at >= sqlc.arg(started)::pg_catalog.timestamptz and occurred_at < sqlc.arg(resumed)::pg_catalog.timestamptz)
) select f.service_id::text as service_id, coalesce(s.name, f.service_id::text)::text as name, f.source, f.kind,
  coalesce(jsonb_agg(jsonb_build_object('id', r.id, 'event_id', r.event_id, 'occurred_at', r.occurred_at, 'received_at', r.received_at, 'attempts', r.attempts, 'result_id', r.result_id) order by r.event_id) filter (where r.id is not null), '[]')::jsonb as receipts
from sources f left join services s on s.id = f.service_id
left join cve_receipts r on r.service_id = f.service_id and r.source = f.source and r.kind = f.kind and r.received_at >= sqlc.arg(resumed)::pg_catalog.timestamptz and r.occurred_at >= sqlc.arg(started)::pg_catalog.timestamptz and r.occurred_at < sqlc.arg(resumed)::pg_catalog.timestamptz
group by f.service_id, s.name, f.source, f.kind order by s.name, f.source, f.kind;

-- name: RecordCVEReceipt :one
insert into cve_receipts (tenant_id, service_id, source, kind, event_id, occurred_at, result_id, sha256)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(source), sqlc.arg(kind), sqlc.arg(event_id), sqlc.narg(occurred_at), sqlc.arg(result_id), sqlc.arg(sha256))
on conflict (tenant_id, service_id, source, kind, event_id) do update set attempts = cve_receipts.attempts + 1, last_received_at = now()
where cve_receipts.sha256 = excluded.sha256 and cve_receipts.occurred_at is not distinct from excluded.occurred_at
returning id::text, received_at, attempts;

-- name: CloseCVEGap :exec
update cve_interruptions set checked_at = now(), checked_by = sqlc.arg(checked_by)::uuid, evidence = sqlc.arg(evidence)::text, reconciliation = sqlc.arg(reconciliation) where id::text = sqlc.arg(id);

-- name: CVEGapHistory :many
select id::text as id, started_at as started, resumed_at::pg_catalog.timestamptz as resumed, checked_at::pg_catalog.timestamptz as checked from cve_interruptions where checked_at is not null order by checked_at desc limit 25;
