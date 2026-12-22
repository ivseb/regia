-- name: HiddenReleaseTarget :one
-- Vero se l'identificativo è di un rilascio o di un piano di un'applicazione riservata che chi legge non vede:
-- l'applicazione è quella del piano, del suo servizio o del rilascio a cui è agganciato.
select exists (
  select 1 from elements ap
  where ap.confidential_root_id is not null and not conf_viewer_ok(ap.confidential_root_id)
    and ap.id in (
      select sv.application_element_id from releases r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id where r.id = sqlc.arg(id)::uuid
      union all select p.application_id from release_plans p where p.id = sqlc.arg(id)::uuid
      union all select sv.application_element_id from release_plans p join services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id where p.id = sqlc.arg(id)::uuid
      union all select sv.application_element_id from release_plans p join releases r on r.tenant_id = p.tenant_id and r.id = p.release_id
        join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id where p.id = sqlc.arg(id)::uuid
    )
)::bool;

-- name: ManualItemOwner :one
select release_id, plan_id from release_manual_items where id = sqlc.arg(id)::uuid;
