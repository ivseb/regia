-- name: DeadlineTenants :many
select tenant_id::text from ext_risk union select tenant_id::text from ict_contracts
union select tenant_id::text from regulatory_notifications where status in ('pending', 'draft');

-- name: MarkContractNoticed :exec
update ict_contracts set expiry_notice_sent_at = now() where id = sqlc.arg(id);

-- name: RiskDues :many
select x.element_id::text as id, 'review'::text as kind, x.review_due as at from ext_risk x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.review_due is not null and x.review_notice_sent_at is null and x.review_due <= sqlc.arg(today)::date + sqlc.arg(days)::int * interval '1 day'
  and not (x.acceptance_stage = 'accepted' and x.accepted_until < sqlc.arg(today)::date)
  and coalesce(o.category, '') not in ('done', 'cancelled')
union all
select x.element_id::text, 'treatment', x.treatment_due from ext_risk x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.treatment_due is not null and x.treatment_notice_sent_at is null and x.treatment is distinct from 'accept'
  and x.treatment_due <= sqlc.arg(today)::date + sqlc.arg(days)::int * interval '1 day' and coalesce(o.category, '') = 'in_progress';

-- name: MarkReviewNoticed :exec
update ext_risk set review_notice_sent_at = now() where element_id = sqlc.arg(id);

-- name: MarkTreatmentNoticed :exec
update ext_risk set treatment_notice_sent_at = now() where element_id = sqlc.arg(id);

-- name: ExpiredAcceptances :many
select element_id::text from ext_risk where acceptance_stage = 'accepted' and accepted_until < sqlc.arg(today)::date;

-- name: ExpireAcceptance :exec
update ext_risk set acceptance_stage = 'expired' where element_id = sqlc.arg(id);

-- name: RiskReviewDeadlines :many
select e.id::text as id, e.ref::text as key, e.title, x.review_due as due_at, (case when true then owners.name end) as owner, (case when true then owners.uid end) as owner_id
from ext_risk x join elements e on e.tenant_id=x.tenant_id and e.id=x.element_id
left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
left join lateral (select coalesce(m.display_name,g.name) as name,sh.member_id::text as uid
 from role_assignments sh join roles sr on sr.tenant_id=sh.tenant_id and sr.id=sh.role_id
 left join members m on m.tenant_id=sh.tenant_id and m.id=sh.member_id
 left join groups g on g.tenant_id=sh.tenant_id and g.id=sh.group_id
 where sh.tenant_id=e.tenant_id and sh.element_id=e.id and sr.key=sqlc.arg(owner_role) order by sh.member_id limit 1) owners on true
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
and coalesce(o.category,'') not in ('done','cancelled') and x.review_due is not null
and (sqlc.arg(sees_all)::bool or element_involved(e.id, sqlc.narg(member)::uuid));

-- name: RiskTreatmentDeadlines :many
select e.id::text as id, e.ref::text as key, e.title, x.treatment_due as due_at, (case when true then owners.name end) as owner, (case when true then owners.uid end) as owner_id
from ext_risk x join elements e on e.tenant_id=x.tenant_id and e.id=x.element_id
left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
left join lateral (select coalesce(m.display_name,g.name) as name,sh.member_id::text as uid
 from role_assignments sh join roles sr on sr.tenant_id=sh.tenant_id and sr.id=sh.role_id
 left join members m on m.tenant_id=sh.tenant_id and m.id=sh.member_id
 left join groups g on g.tenant_id=sh.tenant_id and g.id=sh.group_id
 where sh.tenant_id=e.tenant_id and sh.element_id=e.id and sr.key=sqlc.arg(owner_role) order by sh.member_id limit 1) owners on true
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
and coalesce(o.category,'') not in ('done','cancelled') and x.treatment_due is not null and o.category='in_progress' and lower(o.name)='in trattamento'
and (sqlc.arg(sees_all)::bool or element_involved(e.id, sqlc.narg(member)::uuid));
