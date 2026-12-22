-- name: TenantsWithEndedAccess :many
select distinct tenant_id::text from emergency_accesses where review_status = 'open' and ends_at <= now() and review_due_sent_at is null;

-- name: EndedAccesses :many
select x.id::text as id, m.display_name as member, x.target_label as target, coalesce(x.owner_unit_id::text, '')::text as owner_unit, x.member_id::text as member_id
from emergency_accesses x join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
where x.review_status = 'open' and x.ends_at <= now()
  and x.review_due_sent_at is null
order by x.ends_at for update of x skip locked;

-- name: MarkReviewDueSent :exec
update emergency_accesses set review_due_sent_at = now() where id = $1;

-- name: Reviewers :many
select distinct m::text from (
    select unnest(unit_manager_chain(nullif(sqlc.arg(owner_unit)::text, '')::uuid)) m
    union all select m.id from members m where m.status = 'active' and org_holds(m.id, 'tenant.admin')
) x where m::text <> sqlc.arg(member_id)::text;

-- name: RequestRecipients :many
select distinct m::text from (
    select unnest(unit_manager_chain(sqlc.narg(owner_unit)::uuid)) m
    union all select m.id from members m where m.status = 'active' and org_holds(m.id, 'tenant.admin')
) x where m::text <> sqlc.arg(member_id)::text;
