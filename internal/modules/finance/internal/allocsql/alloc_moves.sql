-- name: AllocationExists :one
select exists (select 1 from budget_allocations where id::text = $1)::boolean as ok;

-- name: MovementList :many
select m.id, m.kind, m.amount_cents, m.counterpart_id,
       coalesce((select coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then nullif(coalesce(e.ref, '') || ' ' || coalesce(e.title, ''), ' ') else sqlc.arg(hidden_label)::text end, c.name)
        from budget_allocations c
        left join org_units u on u.tenant_id = c.tenant_id and u.id = c.org_unit_id
        left join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
        left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
        where c.id = m.counterpart_id), null) as counterpart,
       m.batch_id, m.closure_id, m.transfer_id, m.approval_request_id,
       case when exists (select 1 from budget_allocations c join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
                         where c.id in (m.allocation_id, m.counterpart_id) and not (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer()))) then '' else m.reason end::text as reason,
       mm.display_name as created_by, m.created_at,
       (sum(m.amount_cents) over (order by m.created_at, m.id))::bigint as balance_cents
from budget_movements m left join members mm on mm.tenant_id = m.tenant_id and mm.id = m.created_by
where m.allocation_id::text = sqlc.arg(allocation_id)::text order by m.created_at, m.id;

-- name: AddMovement :exec
insert into budget_movements (tenant_id, id, period_id, allocation_id, kind, amount_cents, counterpart_id, batch_id,
	closure_id, transfer_id, approval_request_id, reason, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: VerifyNode :one
select coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then nullif(coalesce(e.ref, ''), '') else sqlc.arg(hidden_label)::text end, a.name, 'Plafond')::text as label, a.parent_id,
       coalesce((select sum(m.amount_cents) from budget_movements m where m.allocation_id = a.id), 0)::bigint as amount_cents,
       coalesce((select sum(m.amount_cents) from budget_movements m join budget_allocations c on c.tenant_id = m.tenant_id and c.id = m.allocation_id
                 where c.parent_id = a.id), 0)::bigint as children_cents
from budget_allocations a
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where a.id = sqlc.arg(id);

-- name: VerifyParent :one
select coalesce(u.name, case when (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())) then nullif(coalesce(e.ref, ''), '') else sqlc.arg(hidden_label)::text end, a.name, 'Plafond')::text as label,
       coalesce((select sum(m.amount_cents) from budget_movements m where m.allocation_id = a.id), 0)::bigint as amount_cents,
       coalesce((select sum(m.amount_cents) from budget_movements m join budget_allocations c on c.tenant_id = m.tenant_id and c.id = m.allocation_id
                 where c.parent_id = a.id), 0)::bigint as children_cents
from budget_allocations a
left join org_units u on u.tenant_id = a.tenant_id and u.id = a.org_unit_id
left join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where a.id = sqlc.arg(id);

-- name: RootAllocation :one
select id from budget_allocations where period_id = $1 and kind = 'root';

-- name: AddRootAllocation :exec
insert into budget_allocations (tenant_id, id, period_id, kind, name, created_by)
values (app_tenant(), $1, $2, 'root', $3, $4);

-- name: AllocatedSum :one
select coalesce(sum(amount_cents), 0)::bigint as total from budget_movements where allocation_id::text = $1;

-- Budget approvati (non le previsioni) che attingono direttamente dal nodo, nei mesi del suo periodo.
-- name: OwnApprovedSum :one
select coalesce(sum(budget_line_effective(l.id, l.amount_cents)), 0)::bigint as total
from budget_allocations a
join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
join budgets b on b.tenant_id = a.tenant_id and b.allocation_id = a.id and b.status = 'approved' and b.kind <> 'forecast'
join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
  and (l.period is null or (l.period >= date_trunc('month', p.start_date)::date and l.period <= p.end_date))
where a.id = sqlc.arg(id)::uuid;

-- name: DistributedSum :one
select coalesce(sum(m.amount_cents), 0)::bigint as total from budget_movements m
join budget_allocations c on c.tenant_id = m.tenant_id and c.id = m.allocation_id where c.parent_id::text = sqlc.arg(id)::text;

-- name: ElementAllocatable :one
select exists (select 1 from elements e where e.id::text = $1 and e.deleted_at is null and not e.is_draft and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id) or conf_shared_ok(e.shared_read, conf_viewer())))::boolean as ok;

-- name: OrgUnitArchived :one
select archived from org_units where id::text = $1;

-- name: OrgUnitBelow :one
select (sqlc.arg(unit)::uuid in (select org_subtree(sqlc.arg(parent_unit)::uuid)) and sqlc.arg(parent_unit)::uuid <> sqlc.arg(unit)::uuid)::boolean as below;

-- name: AddAllocation :exec
insert into budget_allocations (tenant_id, id, period_id, parent_id, kind, org_unit_id, element_id, nature, funding_source_id, cost_category_id, note, created_by, fund_id, name)
select app_tenant(), sqlc.arg(id), sqlc.arg(period_id), sqlc.arg(parent_id), sqlc.arg(kind), sqlc.narg(org_unit_id), sqlc.narg(element_id), sqlc.narg(nature), sqlc.narg(funding_source_id),
  sqlc.narg(cost_category_id), sqlc.arg(note), sqlc.narg(created_by), sqlc.narg(fund_id), coalesce((select f.name from budget_funds f where f.id = sqlc.narg(fund_id)::uuid), '');

-- Il nodo tolto dall'albero per lo stesso destinatario, natura e fonte: chi lo riaggiunge ritrova la sua storia.
-- name: ArchivedAllocation :one
select id from budget_allocations
where period_id = sqlc.arg(period_id) and parent_id = sqlc.arg(parent_id) and archived
  and org_unit_id is not distinct from sqlc.narg(org_unit_id) and element_id is not distinct from sqlc.narg(element_id)
  and fund_id is not distinct from sqlc.narg(fund_id) and nature is not distinct from sqlc.narg(nature) and funding_source_id is not distinct from sqlc.narg(funding_source_id);

-- name: RestoreAllocation :exec
update budget_allocations set archived = false, note = sqlc.arg(note), cost_category_id = sqlc.narg(cost_category_id) where id = sqlc.arg(id);

-- name: AllocationHead :one
select period_id, kind, parent_id from budget_allocations where id::text = $1;

-- name: AllocationMovementCount :one
select count(*) from budget_movements where allocation_id::text = $1;

-- name: SyncEnvelope :exec
update fiscal_years set envelope_cents = (
	select coalesce(sum(m.amount_cents), 0) from budget_movements m join budget_allocations a on a.tenant_id = m.tenant_id and a.id = m.allocation_id
	join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
	where a.kind = 'root' and p.fiscal_year_id = fiscal_years.id)
where id = sqlc.arg(id)::uuid and exists (select 1 from budget_allocations a join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
                          where a.kind = 'root' and p.fiscal_year_id = fiscal_years.id);

-- name: AllocationParent :one
select period_id, parent_id from budget_allocations where id::text = $1;

-- name: AllocationUsage :one
select (select count(*) from budget_allocations where parent_id = sqlc.arg(id)::uuid and not archived) as children,
       (select count(*) from budgets where allocation_id = sqlc.arg(id)::uuid and status not in ('superseded', 'released')) as budgets;

-- Ogni colonna ha il suo indicatore: senza indicatore resta com'è. La modifica è una sola istruzione
-- per qualunque combinazione di campi.
-- name: PatchAllocation :exec
update budget_allocations set
	end_policy = case when sqlc.arg(set_end_policy)::boolean then sqlc.narg(end_policy)::text else end_policy end,
	note = case when sqlc.arg(set_note)::boolean then sqlc.arg(note)::text else note end,
	archived = case when sqlc.arg(set_archived)::boolean then sqlc.arg(archived)::boolean else archived end,
	nature = case when sqlc.arg(set_nature)::boolean then sqlc.narg(nature)::text else nature end,
	cost_category_id = case when sqlc.arg(set_cost_category)::boolean then sqlc.narg(cost_category_id)::uuid else cost_category_id end
where id::text = sqlc.arg(id)::text;
