-- name: SetInstallationURL :exec
-- Il primo elemento tiene l'esposizione già dichiarata: l'indirizzo arrivato dalla pipeline la completa, non la cambia.
update installations set url = sqlc.arg(url), addresses = jsonb_build_array(jsonb_build_object('url', sqlc.arg(url)::text, 'exposure', exposure, 'note', ''))
  || case when jsonb_array_length(addresses) > 1 then addresses - 0 else '[]'::jsonb end, updated_at = now() where service_id = sqlc.arg(service_id) and environment_id = sqlc.arg(environment_id) and url is null;

-- name: SetInstallationReach :exec
-- Ciò che dichiara la pipeline vale solo dove nessuno ha già scritto; una piattaforma sconosciuta si ignora.
update installations i set exposure = case when i.exposure = '' then sqlc.arg(exposure)::text else i.exposure end,
  addresses = case when i.exposure = '' and sqlc.arg(exposure)::text <> '' then jsonb_build_array(jsonb_build_object('url', coalesce(i.url, ''), 'exposure', sqlc.arg(exposure)::text, 'note', '')) else i.addresses end,
  platform_id = coalesce(i.platform_id, (select p.id from platforms p where lower(p.name) = lower(sqlc.arg(platform)::text) and p.archived_at is null)), updated_at = now()
where i.service_id = sqlc.arg(service_id) and i.environment_id = sqlc.arg(environment_id);
