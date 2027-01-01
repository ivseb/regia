-- name: SetRemovals :exec
update ext_change_request set removals = sqlc.arg(removals)::uuid[] where element_id = sqlc.arg(element_id);

-- name: OpenChange :many
-- La variazione aperta del progetto, al più una.
select x.element_id::text as id, coalesce(e.ref, '')::text as key, x.origin, x.status, x.removals::text[] as removals
from ext_change_request x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
where x.project_id = sqlc.arg(project_id) and x.status in ('draft', 'pending') limit 1;

-- name: ChangeScope :one
select x.status, x.deviations, x.removals::text[] as removals, coalesce(x.blocked_code, '')::text as blocked_code, coalesce(e.ref, '')::text as key
from ext_change_request x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id where x.element_id = sqlc.arg(element_id);

-- name: PendingRemovals :many
-- Le voci che aspettano il sì per uscire dal piano, con la variazione che lo chiede.
select r.item_id::text as item_id, coalesce(e.ref, '')::text as change_key
from ext_change_request x cross join lateral unnest(x.removals) as r(item_id)
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
where x.project_id = any(sqlc.arg(project_ids)::uuid[]) and x.status in ('draft', 'pending');

-- name: ScopeItems :many
-- Le voci di una variazione del perimetro. Il titolo c'è solo se la voce è riservata quanto il progetto: una voce più
-- riservata non si nomina in un testo che legge chiunque veda il progetto.
select i.id::text as id, coalesce(i.ref, '')::text as key, t.key as type_key, (i.deleted_at is not null)::boolean as deleted, coalesce(o.category, '')::text as category,
	coalesce(case when i.confidential_root_id is not distinct from p.confidential_root_id then i.title end, '')::text as title,
	coalesce((select a.removed->>'name' from activities a where a.tenant_id = i.tenant_id and a.element_id = i.id and a.kind = 'state' order by a.id desc limit 1), '')::text as previous_state
from elements i join element_types t on t.tenant_id = i.tenant_id and t.id = i.type_id
join elements p on p.tenant_id = i.tenant_id and p.id = sqlc.arg(project_id)::uuid
left join options o on o.tenant_id = i.tenant_id and o.id = i.state_id
where i.id = any(sqlc.arg(ids)::uuid[]) order by i.created_at, i.id;

-- name: CancelItem :exec
update elements e set state_id = o.id, resolved_at = now(), updated_at = now()
from element_types t join lateral (select x.id from options x where x.tenant_id = t.tenant_id and x.option_set_id = t.state_set_id and x.category = 'cancelled'
	order by x.ordinal limit 1) o on true
where e.id = sqlc.arg(id) and t.tenant_id = e.tenant_id and t.id = e.type_id;

-- name: RequestsOfProject :many
select request_id::text from project_requests where project_id = sqlc.arg(project_id);
