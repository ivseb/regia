-- name: MemberNames :many
select id, display_name from members where id = any(sqlc.arg(ids)::uuid[]);

-- name: ElementLabels :many
select id::text as id, coalesce(ref, '')::text as ref, title from elements where id::text = any(sqlc.arg(ids)::text[]);

-- name: EntityLabels :many
select e.id::text as id, e.ref::text as ref, e.title::text as name from elements e
  join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
  where e.id = any(sqlc.arg(ids)::uuid[]) and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
union all select st.id::text, e.ref::text, e.title::text from approval_steps st
  join approval_requests x on x.tenant_id = st.tenant_id and x.id = st.request_id
  join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
  where st.id = any(sqlc.arg(ids)::uuid[])
union all select x.id::text, e.ref::text, e.title::text from approval_requests x
  join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
  where x.id = any(sqlc.arg(ids)::uuid[])
union all select x.id::text, ''::text, x.title::text from approval_requests x where x.id = any(sqlc.arg(ids)::uuid[]) and x.element_id is null and x.title <> ''
union all select st.id::text, ''::text, x.title::text from approval_steps st join approval_requests x on x.tenant_id = st.tenant_id and x.id = st.request_id
  where st.id = any(sqlc.arg(ids)::uuid[]) and x.element_id is null and x.title <> ''
union all select id::text, ''::text, display_name::text from members where id = any(sqlc.arg(ids)::uuid[])
union all select id::text, ''::text, name::text from groups where id = any(sqlc.arg(ids)::uuid[])
union all select id::text, coalesce(key, '')::text, name::text from roles where id = any(sqlc.arg(ids)::uuid[])
union all select id::text, key::text, name::text from process_definitions where id = any(sqlc.arg(ids)::uuid[])
union all select id::text, key::text, name::text from spaces where id = any(sqlc.arg(ids)::uuid[])
union all select id::text, coalesce(code, '')::text, name::text from org_units where id = any(sqlc.arg(ids)::uuid[])
union all select id::text, ''::text, title::text from config_proposals where id = any(sqlc.arg(ids)::uuid[])
union all select id::text, key::text, name::text from kb_templates where id = any(sqlc.arg(ids)::uuid[]);
