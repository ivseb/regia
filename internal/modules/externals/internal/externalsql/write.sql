-- name: LockService :one
select status, recorded_at is not null as recorded, coalesce(owner_id::text, '')::text as owner_id, coalesce(case when settled_at is null then asked_to::text end, '')::text as asked_to, addresses
from external_services where id = sqlc.arg(id)::uuid for update;

-- name: InsertService :one
insert into external_services (tenant_id, name, addresses, way, recorded_by, recorded_at)
values (app_tenant(), sqlc.arg(name), sqlc.arg(addresses)::text[], sqlc.arg(way), sqlc.narg(recorded_by)::uuid,
  case when sqlc.arg(recorded)::boolean then now() end)
returning id::text;

-- name: SaveService :exec
update external_services set name = sqlc.arg(name), provider = sqlc.arg(provider), way = sqlc.arg(way), purpose = sqlc.arg(purpose),
  people = sqlc.arg(people), data_level = sqlc.arg(data_level), data = sqlc.arg(data), region = sqlc.arg(region), owner_id = sqlc.narg(owner_id)::uuid,
  agreement = sqlc.arg(agreement), agreement_ref = sqlc.arg(agreement_ref), agreement_until = sqlc.narg(agreement_until)::date,
  provider_element_id = case when sqlc.arg(set_provider)::boolean then sqlc.narg(provider_id)::uuid else provider_element_id end, addresses = sqlc.arg(addresses)::text[],
  recorded_at = coalesce(recorded_at, now()), recorded_by = coalesce(recorded_by, sqlc.narg(by)::uuid), updated_at = now()
where id = sqlc.arg(id)::uuid;

-- name: SetStatus :exec
update external_services set status = sqlc.arg(status), status_note = sqlc.arg(note), status_by = sqlc.narg(by)::uuid, status_at = now(), updated_at = now()
where id = sqlc.arg(id)::uuid;

-- name: AcceptGaps :exec
update external_services set accepted = sqlc.arg(gaps)::text[], accepted_note = sqlc.arg(note), accepted_by = sqlc.narg(by)::uuid, accepted_at = now(), updated_at = now()
where id = sqlc.arg(id)::uuid;

-- name: AskToSettle :exec
update external_services set asked_to = sqlc.arg(asked_to)::uuid, asked_by = sqlc.narg(by)::uuid, asked_at = now(), asked_message = sqlc.arg(message), settled_at = null, updated_at = now()
where id = sqlc.arg(id)::uuid;

-- name: Settle :one
update external_services set settled_at = now() where id = sqlc.arg(id)::uuid returning coalesce(asked_by::text, '')::text;

-- name: ActiveMember :one
select exists (select 1 from members where id = sqlc.arg(id)::uuid and status = 'active')::boolean;

-- name: LockCensus :exec
select pg_advisory_xact_lock(hashtextextended('external_services/' || app_tenant()::text, 0));

-- name: AddUse :execrows
insert into external_service_uses (tenant_id, external_service_id, application_id, declared_by)
values (app_tenant(), sqlc.arg(service_id)::uuid, sqlc.arg(application_id)::uuid, sqlc.narg(by)::uuid)
on conflict do nothing;

-- name: RemoveUse :execrows
delete from external_service_uses where external_service_id = sqlc.arg(service_id)::uuid and application_id = sqlc.arg(application_id)::uuid;

-- name: MoveUses :exec
insert into external_service_uses (tenant_id, external_service_id, application_id, declared_by, declared_at)
select tenant_id, sqlc.arg(into_id)::uuid, application_id, declared_by, declared_at from external_service_uses where external_service_id = sqlc.arg(from_id)::uuid
on conflict do nothing;

-- name: MoveSightings :exec
insert into external_service_sightings (tenant_id, external_service_id, service_id, environment, first_seen_at, last_seen_at, gone_at)
select tenant_id, sqlc.arg(into_id)::uuid, service_id, environment, first_seen_at, last_seen_at, gone_at from external_service_sightings where external_service_id = sqlc.arg(from_id)::uuid
on conflict (tenant_id, external_service_id, service_id, environment) do update set first_seen_at = least(external_service_sightings.first_seen_at, excluded.first_seen_at),
  last_seen_at = greatest(external_service_sightings.last_seen_at, excluded.last_seen_at),
  gone_at = case when external_service_sightings.gone_at is null or excluded.gone_at is null then null else greatest(external_service_sightings.gone_at, excluded.gone_at) end;

-- name: SetAddresses :exec
update external_services set addresses = sqlc.arg(addresses)::text[], updated_at = now() where id = sqlc.arg(id)::uuid;

-- name: DeleteService :exec
delete from external_services where id = sqlc.arg(id)::uuid;

-- name: KnownAddresses :many
select x.id::text as id, x.name, x.status, a.address::text as address
from external_services x cross join lateral unnest(x.addresses) as a(address);

-- name: OwnAddresses :many
select distinct (a.value->>'url')::text as url from installations i cross join lateral jsonb_array_elements(i.addresses) a
where i.retired_at is null and coalesce(a.value->>'url', '') <> '';

-- name: Sight :execrows
-- Conta le righe solo quando è una novità: trovato per la prima volta, o di nuovo dopo che non c'era più.
with was as (select gone_at from external_service_sightings s where s.external_service_id = sqlc.arg(external_id)::uuid and s.service_id = sqlc.arg(service_id)::uuid and s.environment = sqlc.arg(environment)),
seen as (insert into external_service_sightings (tenant_id, external_service_id, service_id, environment, first_seen_at, last_seen_at)
  values (app_tenant(), sqlc.arg(external_id)::uuid, sqlc.arg(service_id)::uuid, sqlc.arg(environment), sqlc.arg(at)::timestamptz, sqlc.arg(at)::timestamptz)
  on conflict (tenant_id, external_service_id, service_id, environment) do update set last_seen_at = greatest(external_service_sightings.last_seen_at, excluded.last_seen_at), gone_at = null
  returning 1)
select 1 from seen where not exists (select 1 from was where gone_at is null);

-- name: Lost :execrows
update external_service_sightings set gone_at = sqlc.arg(at)::timestamptz
where service_id = sqlc.arg(service_id)::uuid and environment = sqlc.arg(environment) and gone_at is null and not (external_service_id = any(sqlc.arg(found)::uuid[]));

-- name: EnvironmentName :one
-- Il nome che Regia usa per un ambiente che la pipeline può chiamare in un altro modo.
select coalesce((select name from environments where name = lower(sqlc.arg(name)::text) or lower(sqlc.arg(name)::text) = any(aliases) order by (name = lower(sqlc.arg(name)::text)) desc limit 1), lower(sqlc.arg(name)::text))::text;

-- name: MemberName :one
select coalesce((select display_name from members where id::text = sqlc.arg(id)::text), '')::text;
