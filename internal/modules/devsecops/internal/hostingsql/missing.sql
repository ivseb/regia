-- name: InstallationsToDescribe :many
-- Le installazioni in uso di cui non si sa dove girano o da dove si raggiungono, e quelle già descritte che servono a
-- proporre (stessa rete, stessa applicazione). hosting è ciò che la scheda dell'applicazione dice a parole.
select i.id::text as id, i.service_id::text as service_id, s.name as service, e.name as environment, e.is_production, coalesce(i.url, '')::text as url,
  i.exposure, jsonb_array_length(i.addresses)::int as addresses, coalesce(i.platform_id::text, '')::text as platform_id, ae.id::text as application_id, coalesce(ae.ref, '')::text as application_key, ae.title as application,
  coalesce(a.hosting, '')::text as hosting,
  exists (select 1 from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category = 'dependency'
    where r.tenant_id = ae.tenant_id and r.target_id = ae.id) as called,
  i.addresses as address_list, i.platform_said, i.declared, i.declared_kept
from installations i
join services s on s.tenant_id = i.tenant_id and s.id = i.service_id and s.archived_at is null
join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id and not e.ignored and not e.temporary
join elements ae on ae.tenant_id = s.tenant_id and ae.id = s.application_element_id and ae.deleted_at is null
  and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id and coalesce(a.lifecycle, '') <> 'retired'
where i.retired_at is null
order by lower(ae.title), e.is_production desc, e.name, s.name;

-- name: InstallationsToSettle :many
-- Le installazioni scelte su cui la pipeline dice altro. Chi guarda deve poter vedere l'applicazione.
select i.id::text as id, i.addresses, coalesce(i.platform_id::text, '')::text as platform_id, i.platform_said, i.declared
from installations i
join services s on s.tenant_id = i.tenant_id and s.id = i.service_id and s.archived_at is null
join elements ae on ae.tenant_id = s.tenant_id and ae.id = s.application_element_id and ae.deleted_at is null
  and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
where i.id::text = any(sqlc.arg(ids)::text[]) and i.declared is not null and not i.declared_kept
order by i.id for update of i;

-- name: InstallationSettle :exec
update installations set addresses = sqlc.arg(addresses), url = nullif(sqlc.arg(url)::text, ''), exposure = sqlc.arg(exposure), platform_id = sqlc.narg(platform_id)::uuid,
  platform_said = sqlc.arg(platform_said), updated_at = now() where id::text = sqlc.arg(id)::text;

-- name: InstallationKeep :exec
update installations set declared_kept = true, updated_at = now() where id::text = sqlc.arg(id)::text;
