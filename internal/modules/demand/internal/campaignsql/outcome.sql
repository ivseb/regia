-- name: PortfolioCampaign :one
-- La campagna che decide per la graduatoria: quella aperta prima di quelle chiuse, poi quella dell'esercizio che alimenta il
-- portafoglio, poi la più vicina. Un esercizio chiuso o già finito non ha più niente da dire sulle richieste di oggi.
select c.id from demand_campaigns c
join fiscal_years f on f.tenant_id = c.tenant_id and f.id = c.fiscal_year_id
left join finance_settings fs on fs.tenant_id = c.tenant_id
where c.status in ('open', 'closed') and f.status <> 'closed' and f.end_date >= current_date
order by (c.status = 'open') desc, coalesce(f.id = fs.portfolio_fiscal_year_id, false) desc, abs(f.start_date - current_date), c.created_at desc
limit 1;

-- name: RequestPeople :many
-- Chi ha chiesto e chi è sponsor, scritti sulla richiesta. I ruoli dell'organizzazione qui non contano: «richiedente» lo hanno tutti
-- quelli che usano il portale.
select distinct m.id::text from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key in ('requester', 'sponsor')
join members m on m.tenant_id = ra.tenant_id and m.status = 'active' and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
where ra.element_id = sqlc.arg(element_id)::uuid and assignment_active(ra.valid_from, ra.expires_at);

-- name: ClosingBaseline :one
-- La fotografia scritta alla chiusura: quelle scritte dopo dicono com'è andata, non che cosa si era deciso.
select p.id from portfolio_baselines p join demand_campaigns c on c.tenant_id = p.tenant_id and c.id = p.campaign_id
where c.id = $1 and p.taken_at <= c.closed_at order by p.taken_at desc, p.id limit 1;

-- name: CampaignYearOf :one
select c.fiscal_year_id from ext_demand d join demand_campaigns c on c.tenant_id = d.tenant_id and c.id = d.campaign_id
where d.element_id = sqlc.arg(element_id)::uuid and c.status = 'closed';
