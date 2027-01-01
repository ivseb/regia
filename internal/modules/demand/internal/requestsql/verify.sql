-- name: EstimateCheck :one
select d.estimate_low_cents, d.estimate_high_cents,
       (d.estimate_low_cents is not null or d.estimate_high_cents is not null)::boolean as has_estimate,
       (d.estimate_verified_at is not null and d.estimate_verified_low_cents is not distinct from d.estimate_low_cents
        and d.estimate_verified_high_cents is not distinct from d.estimate_high_cents)::boolean as verified,
       m.display_name as verified_by, d.estimate_verified_at as verified_at
from ext_demand d left join members m on m.tenant_id = d.tenant_id and m.id = d.estimate_verified_by
where d.element_id = sqlc.arg(element_id)::uuid;

-- name: VerifyEstimate :exec
update ext_demand set estimate_verified_by = sqlc.narg(verified_by)::uuid,
    estimate_verified_at = case when sqlc.narg(verified_by)::uuid is null then null else now() end,
    estimate_verified_low_cents = case when sqlc.narg(verified_by)::uuid is null then null else estimate_low_cents end,
    estimate_verified_high_cents = case when sqlc.narg(verified_by)::uuid is null then null else estimate_high_cents end
where element_id = sqlc.arg(element_id)::uuid;

-- name: VerifiersOf :many
select distinct coalesce(m.display_name, g.name, '')::text as name, ra.member_id
from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
where ra.element_id = sqlc.arg(element_id)::uuid and r.key = any(sqlc.arg(roles)::text[]) and ra.revoked_at is null
order by 1;

-- name: EstimatesOfWork :many
-- Le stime dietro a un budget: quella della richiesta o, se il budget è di un progetto, quelle delle richieste confluite.
select d.element_id::text as id, d.estimate_low_cents, d.estimate_high_cents,
       (d.estimate_verified_at is not null and d.estimate_verified_low_cents is not distinct from d.estimate_low_cents
        and d.estimate_verified_high_cents is not distinct from d.estimate_high_cents)::boolean as verified,
       coalesce(d.estimate_verified_by::text, '')::text as verifier_id, coalesce(m.display_name, '')::text as verified_by
from ext_demand d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members m on m.tenant_id = d.tenant_id and m.id = d.estimate_verified_by
where d.element_id = sqlc.arg(element_id)::uuid
   or d.element_id in (select r.request_id from project_requests r where r.project_id = sqlc.arg(element_id)::uuid and r.carries_request_scope);
