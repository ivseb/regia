-- name: OpenCollections :many
-- Le campagne aperte con le date della raccolta: la regola sugli invii si decide su tutte insieme.
select c.title, c.hold_submissions, p.starts_on, p.ends_on
from demand_campaigns c
left join demand_campaign_phases p on p.tenant_id = c.tenant_id and p.campaign_id = c.id and p.key = 'collect'
where c.status = 'open'
order by p.starts_on nulls last, c.created_at;

-- name: SubmissionExempt :one
-- Non aspettano la raccolta gli obblighi normativi e le richieste già inviate una volta, tornate indietro per una correzione.
select (coalesce((select d.is_mandatory from ext_demand d where d.element_id = sqlc.arg(element_id)::uuid), false)
    or exists (select 1 from activities a where a.element_id = sqlc.arg(element_id)::uuid and a.kind = 'state'
               and a.removed->>'name' = sqlc.arg(from_state)::text))::boolean;

-- name: CampaignHoldingBudget :one
-- Un obbligo normativo non aspetta. fund_id dice che la gara riguarda solo i budget pagati da quel fondo. A campagna chiusa
-- aspettano solo le richieste dentro, finché non si decide per tutte insieme.
select c.id, c.title, c.fund_id, (c.status = 'closed')::boolean as in_approval from demand_campaigns c
where c.fiscal_year_id = sqlc.arg(fiscal_year_id)::uuid
  and (c.status = 'open' and c.hold_budgets
    or c.status = 'closed' and exists (select 1 from approval_requests rq where rq.tenant_id = c.tenant_id and rq.id = c.approval_request_id and rq.status = 'pending')
      and exists (select 1 from portfolio_baselines p join portfolio_baseline_items i on i.tenant_id = p.tenant_id and i.baseline_id = p.id and i.inside
                  where p.tenant_id = c.tenant_id and p.campaign_id = c.id and p.taken_at = c.closed_at and i.element_id = sqlc.arg(element_id)::uuid))
  and exists (select 1 from ext_demand d where d.element_id = sqlc.arg(element_id)::uuid and not d.is_mandatory);
