-- name: ListFunds :many
select id::text as id, name from budget_funds where not archived order by name;

-- name: FundExists :one
select exists (select 1 from budget_funds where id::text = sqlc.arg(id)::text and not archived)::boolean;

-- name: FundThreshold :one
select coalesce(propose_over_cents, 0)::bigint from budget_funds where id = $1;

-- name: ListProposals :many
select element_id::text as element_id, amount_cents, later_cents, asked_cents, later_asked_cents, note from demand_campaign_proposals where campaign_id = $1;

-- name: SaveProposal :exec
insert into demand_campaign_proposals (tenant_id, campaign_id, element_id, amount_cents, later_cents, asked_cents, later_asked_cents, note, updated_by)
values (app_tenant(), @campaign_id, @element_id, @amount_cents, @later_cents, @asked_cents, @later_asked_cents, @note, sqlc.narg(updated_by))
on conflict (tenant_id, campaign_id, element_id) do update set amount_cents = excluded.amount_cents, later_cents = excluded.later_cents,
  asked_cents = excluded.asked_cents, later_asked_cents = excluded.later_asked_cents, note = excluded.note, updated_by = excluded.updated_by, updated_at = now();
