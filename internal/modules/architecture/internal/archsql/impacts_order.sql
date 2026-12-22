-- name: LockRequestAreas :exec
select 1 from elements where id = $1 for update;

-- name: NextPriority :one
select case when true then max(priority_order) + 1 end from ext_impact where request_id = $1;

-- name: ImpactAreasInOrder :many
select x.element_id, ap.title, (coalesce(o.category, '') = 'cancelled' or x.change_kind in ('none','verify','pending'))::boolean as cancelled, (impact_priority(x.element_id) is not null)::boolean as placed
from ext_impact x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
join elements ap on ap.tenant_id = x.tenant_id and ap.id = x.application_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.request_id = $1 order by impact_priority(x.element_id) nulls last, e.number;

-- name: ClearPriorityOrder :exec
update ext_impact set priority_order = null where request_id = $1 and priority_order is not null;

-- name: SetPriorityOrder :exec
update ext_impact x set priority_order = o.ord
from unnest(sqlc.arg(ids)::uuid[]) with ordinality o(id, ord) where x.request_id = sqlc.arg(request_id) and x.element_id = o.id;
