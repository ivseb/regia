-- name: ReopenCampaign :exec
-- Le fotografie già scritte restano: qui la campagna smette solo di puntare all'ultima.
update demand_campaigns set status = 'open', closed_at = null, closed_by = null, baseline_id = null, approval_request_id = null, approve_to = '', updated_at = now() where id = @id;

-- name: BudgetsSentSinceClosing :one
-- Quanti budget decisi in questa gara sono già andati in approvazione: da lì la decisione non si può più cambiare. Chi è
-- pagato da altri non sta nella fotografia e non conta.
select count(distinct b.id)::int
from demand_campaigns c
join portfolio_baselines p on p.tenant_id = c.tenant_id and p.campaign_id = c.id and p.taken_at >= c.closed_at
join portfolio_baseline_items i on i.tenant_id = p.tenant_id and i.baseline_id = p.id
join budgets b on b.tenant_id = i.tenant_id and b.element_id = i.element_id and b.fiscal_year_id = c.fiscal_year_id
where c.id = @id and c.status = 'closed' and b.kind <> 'forecast' and b.status <> 'draft' and b.submitted_at >= c.closed_at;

-- name: DecidedInCampaign :one
-- Che cosa ha deciso per la richiesta la campagna chiusa dell'esercizio, secondo la fotografia scritta alla chiusura: quelle
-- scritte dopo dicono com'è andata, non che cosa si era deciso.
select c.id, c.title, coalesce(c.fund_id::text, '')::text as fund_id, i.inside, i.amount_cents, i.later_cents, coalesce(i.asked_cents, i.amount_cents)::bigint as asked_cents, i.note,
  c.approved_at, coalesce(c.approved_by::text, '')::text as approved_by,
  exists (select 1 from approval_requests rq where rq.tenant_id = c.tenant_id and rq.id = c.approval_request_id and rq.status = 'pending')::boolean as waits
from demand_campaigns c
join lateral (
  select p.id from portfolio_baselines p
  where p.tenant_id = c.tenant_id and p.campaign_id = c.id and p.taken_at <= c.closed_at
  order by p.taken_at desc, p.id limit 1
) p on true
join portfolio_baseline_items i on i.tenant_id = c.tenant_id and i.baseline_id = p.id and i.element_id = @element_id
where c.fiscal_year_id = sqlc.arg(fiscal_year_id)::uuid and c.status = 'closed' and i.amount_source <> 'none';
