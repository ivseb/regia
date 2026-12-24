-- name: AppByID :one
-- Le tre ricerche di un'applicazione (per identificativo, chiave o codice) escludono le cancellate e le riservate.
select e.id, e.ref, e.title, coalesce(a.code, '')::text as code
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'application'
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = sqlc.arg(id)::uuid;

-- name: AppByKey :one
select e.id, e.ref, e.title, coalesce(a.code, '')::text as code
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'application'
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = (select element_ref_id(sqlc.arg(ref)::text));

-- name: AppByCode :one
select e.id, e.ref, e.title, coalesce(a.code, '')::text as code
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'application'
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and lower(a.code) = lower(sqlc.arg(code)::text) limit 1;

-- name: AppOwnerManager :one
-- Chi guida il team responsabile dell'applicazione (nessuna riga: l'applicazione non ha un team).
select t.manager_id from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where a.element_id = sqlc.arg(app_id)::uuid;

-- name: AppOwnerPerson :one
select m.id, m.display_name from ext_application x join org_units t on t.tenant_id = x.tenant_id and t.id = x.owner_team_id
join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id where x.element_id = sqlc.arg(app_id)::uuid;

-- name: IsAppOwnerManager :one
select exists (select 1 from ext_application x join org_units t on t.tenant_id = x.tenant_id and t.id = x.owner_team_id
    where x.element_id = sqlc.arg(app_id)::uuid and t.manager_id = sqlc.narg(viewer)::uuid);

-- name: ListApplications :many
-- Le applicazioni con i conti: tutte a chi gestisce o audita, quelle del proprio team a un responsabile.
select e.id, e.ref, e.title, coalesce(x.code, '')::text as code, lm.id as owner_id, lm.display_name as owner_name,
       (select count(*) from app_accounts c where c.application_id = e.id and c.status = 'active') as accounts,
       (select count(*) from app_accounts c where c.application_id = e.id and c.status = 'active' and c.member_id is null) as unmatched,
       (select count(*) from app_accounts c join members m on m.tenant_id = c.tenant_id and m.id = c.member_id
         where c.application_id = e.id and c.status = 'active' and m.status = 'suspended') as suspended,
       (select count(*) from app_accounts c where c.application_id = e.id and c.status = 'active' and c.privileged) as privileged,
       (select count(*) from access_review_items i where i.application_id = e.id and i.outcome = 'app_requested') as requested,
       case when true then (select max(created_at) from app_account_imports i where i.application_id = e.id) end as last_import_at,
       case when true then (select max(c.closed_at) from access_campaigns c where c.kind = 'applications' and c.status = 'closed'
         and jsonb_exists(c.scope->'applications', e.id::text)) end as last_review_at
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'application'
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
join ext_application x on x.tenant_id = e.tenant_id and x.element_id = e.id
left join org_units tm on tm.tenant_id = x.tenant_id and tm.id = x.owner_team_id
left join members lm on lm.tenant_id = tm.tenant_id and lm.id = tm.manager_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
  and (sqlc.arg(see_all)::bool or tm.manager_id = sqlc.narg(viewer)::uuid)
order by lower(e.title) limit 5000;
