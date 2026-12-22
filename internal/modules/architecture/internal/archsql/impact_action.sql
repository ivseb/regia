-- name: TouchedApplications :many
select distinct a.target_id, coalesce(x.owner_team_id::text, '')::text as team, e.title
from relations c
join relation_types ct on ct.tenant_id = c.tenant_id and ct.id = c.type_id and ct.key = sqlc.arg(concerns_key)
join relations a on a.tenant_id = c.tenant_id and a.source_id = c.target_id
join relation_types at on at.tenant_id = a.tenant_id and at.id = a.type_id and at.key in ('composed_of', 'uses')
join ext_application x on x.tenant_id = a.tenant_id and x.element_id = a.target_id
join elements e on e.tenant_id = a.tenant_id and e.id = a.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
where c.source_id = sqlc.arg(request_id)
  and not exists (select 1 from ext_impact i join elements ie on ie.tenant_id = i.tenant_id and ie.id = i.element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
                  where i.request_id = sqlc.arg(request_id) and i.application_id = a.target_id)
order by e.title;
