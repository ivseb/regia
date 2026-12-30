-- name: CitedApplications :many
-- Le applicazioni citate dal documento da cui la richiesta è nata. Quando la richiesta ha un impatto su una di loro, parla
-- l'impatto. Un'applicazione riservata a chi legge non dà né chiave né team: resta il nome scritto nel documento.
select c.id::text as id, c.name, c.effect, c.note, (c.application_id is not null)::boolean as registered,
       e.id as application_id, e.ref as application_key, t.name as team
from request_applications c
left join elements e on e.tenant_id = c.tenant_id and e.id = c.application_id and e.deleted_at is null
    and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where c.request_id = sqlc.arg(request_id)::uuid and not c.dropped
  and not exists (select from ext_impact x join elements i on i.tenant_id = x.tenant_id and i.id = x.element_id and i.deleted_at is null
                  left join options o on o.tenant_id = i.tenant_id and o.id = i.state_id
                  where x.tenant_id = c.tenant_id and x.request_id = c.request_id and x.application_id = c.application_id
                    and coalesce(o.category, '') <> 'cancelled')
order by c.ordinal, c.name;

-- name: SaveCitedApplication :exec
insert into request_applications (request_id, application_id, name, effect, note, ordinal)
values (sqlc.arg(request_id)::uuid, sqlc.narg(application_id)::uuid, sqlc.arg(name), sqlc.arg(effect), sqlc.arg(note), sqlc.arg(ordinal))
on conflict (tenant_id, request_id, lower(name)) do update set effect = excluded.effect, note = excluded.note, ordinal = excluded.ordinal,
    application_id = coalesce(excluded.application_id, request_applications.application_id);

-- name: ForgetCitedApplications :exec
-- Quelle che il documento non cita più.
delete from request_applications where request_id = sqlc.arg(request_id)::uuid and lower(name) <> all(sqlc.arg(names)::text[]);

-- name: CitedApplication :one
select request_id::text as request_id, name, effect, note, application_id from request_applications
where id = sqlc.arg(id)::uuid and not dropped for update;

-- name: LinkCitedApplication :exec
update request_applications set application_id = sqlc.arg(application_id)::uuid where id = sqlc.arg(id)::uuid;

-- name: DropCitedApplication :exec
update request_applications set dropped = true where id = sqlc.arg(id)::uuid;
