-- name: ForeignServiceName :one
select coalesce((select name from services where tenant_id = app_tenant() and not (name = any(@names::text[])) order by name limit 1), '')::text as name;

-- name: AddEnvironment :exec
insert into environments (tenant_id, name, is_production, ordinal, kind) values (app_tenant(), $1, $2, $3, $4);

-- name: AddSupplierUnit :exec
insert into org_units (tenant_id, name, kind, visibility) values (app_tenant(), $1, 'supplier', 'restricted') on conflict do nothing;

-- name: AssignSupplier :exec
insert into role_assignments (tenant_id, role_id, holder_unit_id, element_id, valid_from, expires_at, origin)
select app_tenant(), r.id, s.id, a.element_id, current_date - 60, current_date + 300, 'system'
from org_units s, ext_application a, roles r
where s.kind = 'supplier' and s.name = @supplier::text and a.code = @code::text and r.key = 'supplier'
  and not exists (select 1 from role_assignments x where x.role_id = r.id and x.holder_unit_id = s.id and x.element_id = a.element_id
    and x.revoked_at is null and x.expires_at > current_date + 30);

-- name: ApplicationElementByCode :one
select element_id::text from ext_application where tenant_id = app_tenant() and code = @code::text;

-- name: ApplicationRefByCode :one
select e.ref::text from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id where a.tenant_id = app_tenant() and a.code = @code::text;

-- name: AssetIDByTitle :one
select e.id::text from elements e join ext_logical_asset x on x.tenant_id = e.tenant_id and x.element_id = e.id
where e.tenant_id = app_tenant() and e.title = $1 and e.deleted_at is null limit 1;

-- name: ReleaseIDByVersion :one
select r.id::text from releases r join services s on s.tenant_id = r.tenant_id and s.id = r.service_id
where r.tenant_id = app_tenant() and s.name = @service::text and r.version = @version::text order by r.released_at limit 1;

-- name: AddressInstallations :exec
with described as (
  select i.id, case when sv.name in ('web-spedizioni', 'portale-partner') and e.is_production then 'internet' else 'internal' end as exposure,
    'https://' || sv.name || case when e.name = 'produzione' then '' else '-' || e.name end || '.esempio.test' as url
  from installations i join services sv on sv.tenant_id = i.tenant_id and sv.id = i.service_id
  join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id
  where i.tenant_id = app_tenant() and sv.name <> 'app-corrieri')
update installations i set exposure = d.exposure, url = d.url, addresses = jsonb_build_array(jsonb_build_object('url', d.url, 'exposure', d.exposure, 'note', ''))
from described d where i.id = d.id and i.tenant_id = app_tenant();

-- name: SignalInstallation :exec
update installations i set signal_at = @signal_at::pg_catalog.timestamptz, health = 'healthy' from services s, environments e
where i.tenant_id = app_tenant() and s.tenant_id = i.tenant_id and s.id = i.service_id and e.tenant_id = i.tenant_id and e.id = i.environment_id and s.name = @service::text and e.name = @environment::text;
