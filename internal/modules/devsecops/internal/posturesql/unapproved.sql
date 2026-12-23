-- name: WatchedApplications :many
-- Le applicazioni in uso, comprese le riservate: ognuna si dice solo a chi la può vedere.
select a.element_id::text as id from ext_application a
join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null
where coalesce(a.lifecycle, '') <> 'retired' and a.joined_into is null;

-- name: TellUnapproved :many
-- Segna le installazioni di cui si avvisa adesso. La stessa versione rimessa nello stesso posto non si ripete.
update deployments d set approval_told_at = now()
where d.id::text = any(sqlc.arg(ids)::text[]) and not exists (select 1 from deployments o
  where o.tenant_id = d.tenant_id and o.service_id is not distinct from d.service_id and o.environment_id = d.environment_id
    and o.application_element_id = d.application_element_id and o.version = d.version and o.approval_told_at is not null)
returning d.id::text as id;
