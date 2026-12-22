-- name: PlannedByImpacts :one
select exists(select 1 from delivery_impacts x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and e.start_at is not null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.request_id = $1 and coalesce(o.category, '') <> 'cancelled');

-- name: WritePeriod :exec
update elements set start_at = $2, due_at = $3, updated_by = coalesce($4, updated_by) where id = $1;
