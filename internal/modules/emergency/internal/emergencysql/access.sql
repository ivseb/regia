-- name: AccessByID :one
select x.id::text as id, x.member_id::text as member_id, m.display_name as member_name, r.name as role_name, x.unit_id, x.element_id, x.target_label as target, x.reason,
    x.starts_at, x.ends_at, (x.ends_at > now() and coalesce(ra.revoked_at is null, true))::boolean as active, x.review_status, x.review_outcome,
    coalesce(x.review_note, '')::text as review_note, rb.display_name as reviewed_by, x.reviewed_at,
    (x.review_status = 'open' and (sqlc.narg(me)::uuid is not null and x.member_id <> sqlc.narg(me)::uuid and sqlc.narg(me)::uuid = any(unit_manager_chain(x.owner_unit_id))))::boolean as can_review
from emergency_accesses x
join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
join roles r on r.tenant_id = x.tenant_id and r.id = x.role_id
left join role_assignments ra on ra.tenant_id = x.tenant_id and ra.id = x.assignment_id
left join members rb on rb.tenant_id = x.tenant_id and rb.id = x.reviewed_by
where x.id = sqlc.arg(id)::uuid;

-- name: ListAccesses :many
select x.id::text as id, x.member_id::text as member_id, m.display_name as member_name, r.name as role_name, x.unit_id, x.element_id, x.target_label as target, x.reason,
    x.starts_at, x.ends_at, (x.ends_at > now() and coalesce(ra.revoked_at is null, true))::boolean as active, x.review_status, x.review_outcome,
    coalesce(x.review_note, '')::text as review_note, rb.display_name as reviewed_by, x.reviewed_at,
    (x.review_status = 'open' and (sqlc.narg(me)::uuid is not null and x.member_id <> sqlc.narg(me)::uuid and sqlc.narg(me)::uuid = any(unit_manager_chain(x.owner_unit_id))))::boolean as can_review
from emergency_accesses x
join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
join roles r on r.tenant_id = x.tenant_id and r.id = x.role_id
left join role_assignments ra on ra.tenant_id = x.tenant_id and ra.id = x.assignment_id
left join members rb on rb.tenant_id = x.tenant_id and rb.id = x.reviewed_by
where case sqlc.arg(scope)::text
    when 'mine' then x.member_id = sqlc.narg(me)::uuid
    else x.review_status = sqlc.arg(scope)::text
        and (sqlc.arg(all_units)::boolean or (sqlc.narg(me)::uuid is not null and sqlc.narg(me)::uuid = any(unit_manager_chain(x.owner_unit_id))))
    end
order by x.ends_at desc limit 500;

-- name: CloseReview :exec
update emergency_accesses set review_status = 'closed', review_outcome = $2, review_note = $3,
    reviewed_by = sqlc.narg(reviewed_by), reviewed_at = now() where id = $1;

-- name: RevokeAccessAssignment :exec
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(), revoked_by = sqlc.narg(revoked_by),
    revoke_reason = left(sqlc.arg(note)::text, 2000) where id = (select assignment_id from emergency_accesses where id = sqlc.arg(access_id)::uuid) and revoked_at is null;
