-- name: SetCampaignApproval :exec
-- Chiesta di nuovo dopo un no, la decisione di prima non conta più.
update demand_campaigns set approval_request_id = sqlc.narg(request_id), approve_to = @approve_to, updated_at = now() where id = @id;

-- name: MarkCampaignApproved :exec
update demand_campaigns set approved_at = now(), approved_by = sqlc.narg(approved_by), updated_at = now() where id = @id;

-- name: CampaignOfApproval :one
select id from demand_campaigns where approval_request_id = @request_id::uuid and approved_at is null for update;

-- name: CampaignApprovalState :one
select c.approve_to, c.approved_at, coalesce(m.display_name, '')::text as approved_by, coalesce(c.approval_request_id::text, '')::text as request_id,
       coalesce(rq.status, '')::text as status, coalesce(rq.requested_by::text, '')::text as asked_by
from demand_campaigns c
left join members m on m.tenant_id = c.tenant_id and m.id = c.approved_by
left join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.approval_request_id
where c.id = @id;

-- name: FundBody :one
select coalesce((select f.body_id::text from budget_funds f join governance_bodies b on b.tenant_id = f.tenant_id and b.id = f.body_id and not b.archived
                 where f.id::text = @fund_id::text), '')::text as body_id;

-- name: DecidingBodies :many
select id, name from governance_bodies where not archived order by lower(name), id;

-- name: AddLeftover :exec
insert into demand_campaign_leftovers (campaign_id, element_id, reason, code, params) values (@campaign_id, @element_id, @reason, @code, @params)
on conflict (tenant_id, campaign_id, element_id) do update set reason = excluded.reason, code = excluded.code, params = excluded.params;

-- name: ListLeftovers :many
-- Chi è ancora indietro: senza il budget approvato, o mai entrata nella fase scelta. Le altre si sono messe in pari dopo.
select l.element_id, coalesce(e.ref, '')::text as ref, e.title, l.reason, l.code, l.params
from demand_campaign_leftovers l
join demand_campaigns c on c.tenant_id = l.tenant_id and c.id = l.campaign_id
join elements e on e.tenant_id = l.tenant_id and e.id = l.element_id and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where l.campaign_id = @campaign_id and coalesce(o.category, 'todo') in ('todo', 'in_progress')
  and not (exists (select 1 from budgets b where b.tenant_id = l.tenant_id and b.element_id = l.element_id and b.fiscal_year_id = c.fiscal_year_id
                   and b.status = 'approved' and b.kind <> 'forecast')
           and (c.approve_to = '' or lower(o.name) = lower(c.approve_to)
                or exists (select 1 from activities a where a.tenant_id = l.tenant_id and a.element_id = l.element_id and a.kind = 'state'
                           and a.created_at >= c.approved_at and lower(a.added->>'name') = lower(c.approve_to))))
order by e.number;

-- name: DecidedForGate :one
-- La campagna approvata vale una volta sola per il passaggio: se la richiesta torna indietro e lo chiede di nuovo, si decide.
select c.title, c.approved_at, coalesce(c.approved_by::text, '')::text as approved_by
from demand_campaigns c
join lateral (
  select p.id from portfolio_baselines p
  where p.tenant_id = c.tenant_id and p.campaign_id = c.id and p.taken_at <= c.closed_at
  order by p.taken_at desc, p.id limit 1
) p on true
join portfolio_baseline_items i on i.tenant_id = c.tenant_id and i.baseline_id = p.id and i.element_id = @element_id::uuid and i.inside
where c.status = 'closed' and c.approved_at is not null and lower(c.approve_to) = lower(@stage::text)
  and not exists (select 1 from approval_requests rq where rq.tenant_id = c.tenant_id and rq.element_id = @element_id::uuid and rq.subject = 'stage_gate'
                  and rq.stage = @stage::text and rq.status <> 'cancelled' and rq.closed_at >= c.approved_at)
order by c.approved_at desc limit 1;

-- name: RenameApprovePhase :exec
update demand_campaigns set approve_to = @new_name where lower(approve_to) = @old_name::text;

-- name: CampaignAsked :one
select id from demand_campaigns where approval_request_id = @request_id::uuid;
