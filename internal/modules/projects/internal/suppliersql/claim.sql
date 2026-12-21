-- name: ClaimState :one
select
exists (select 1 from ext_progress_claim c join elements e on e.id = c.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  where c.work_package_id = $1 and c.status = 'submitted'),
(select c.percent from ext_progress_claim c join elements e on e.id = c.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  where c.work_package_id = $1 and c.status = 'accepted' and c.percent is not null order by c.number desc limit 1) as last_percent,
coalesce((select max(number) from ext_progress_claim where work_package_id = $1), 0) + 1 as next_number;

-- name: AddClaim :exec
insert into ext_progress_claim (tenant_id, element_id, project_id, work_package_id, number, period_end,
percent, amount_cents, note, submitted_by) values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ClaimParents :one
select project_id::text, work_package_id::text from ext_progress_claim where element_id = $1;

-- name: DecideClaim :execrows
update ext_progress_claim set status = $2, decided_by = $3, decided_at = now(), decision_note = $4
where element_id = $1 and status = 'submitted';

-- name: ClaimNumber :one
select work_package_id::text, number from ext_progress_claim where element_id = $1;

-- name: ClaimProgress :one
select coalesce(w.contract_amount_cents, (select ic.annual_cost_cents from ict_contracts ic where ic.tenant_id = w.tenant_id and ic.id = w.contract_id)),
coalesce((select jsonb_agg(jsonb_build_object('Percent', c.percent::float8, 'Amount', c.amount_cents) order by c.number)
  from ext_progress_claim c join elements ce on ce.tenant_id = c.tenant_id and ce.id = c.element_id and ce.deleted_at is null and (ce.confidential_root_id is null or conf_viewer_ok(ce.confidential_root_id))
  where c.work_package_id = w.element_id and c.status = 'accepted'), '[]'::jsonb) as claims
from ext_work_package w where w.element_id = $1;

-- name: AddProgress :exec
insert into ext_plan_progress (tenant_id, element_id, percent, note, member_id)
values (app_tenant(), $1, $2, $3, $4);

-- name: WithdrawClaim :exec
update ext_progress_claim set status = 'withdrawn', decided_at = now() where element_id = $1 and status = 'submitted';
