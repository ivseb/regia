-- name: EstimateProposalOf :one
select p.low_cents, p.high_cents, p.base_low_cents, p.base_high_cents, p.reason, p.proposed_by::text as proposed_by, m.display_name as by_name, p.proposed_at,
       p.declined_reason, a.display_name as declined_name, p.declined_at
from request_estimate_proposals p
join ext_demand d on d.tenant_id = p.tenant_id and d.element_id = p.element_id
     and p.base_low_cents is not distinct from d.estimate_low_cents and p.base_high_cents is not distinct from d.estimate_high_cents
join members m on m.tenant_id = p.tenant_id and m.id = p.proposed_by
left join members a on a.tenant_id = p.tenant_id and a.id = p.declined_by
where p.element_id = sqlc.arg(element_id)::uuid;

-- name: ProposeEstimate :exec
insert into request_estimate_proposals (element_id, low_cents, high_cents, base_low_cents, base_high_cents, reason, proposed_by)
select d.element_id, sqlc.narg(low_cents)::bigint, sqlc.arg(high_cents)::bigint, d.estimate_low_cents, d.estimate_high_cents,
       sqlc.arg(reason), sqlc.arg(proposed_by)::uuid
from ext_demand d where d.element_id = sqlc.arg(element_id)::uuid
on conflict (tenant_id, element_id) do update set low_cents = excluded.low_cents, high_cents = excluded.high_cents,
    base_low_cents = excluded.base_low_cents, base_high_cents = excluded.base_high_cents, reason = excluded.reason,
    proposed_by = excluded.proposed_by, proposed_at = now(), declined_reason = null, declined_by = null, declined_at = null;

-- name: DeclineEstimate :exec
update request_estimate_proposals set declined_reason = sqlc.arg(reason)::text, declined_by = sqlc.arg(declined_by)::uuid, declined_at = now()
where element_id = sqlc.arg(element_id)::uuid;

-- name: DropEstimateProposal :exec
delete from request_estimate_proposals where element_id = sqlc.arg(element_id)::uuid;

-- name: EstimatesToLookAt :many
-- Le stime non ancora confermate delle richieste in cui il membro ha uno dei ruoli, o che gli sono affidate. Quelle dove
-- chi decide ha già risposto a una proposta non tornano.
select e.id::text as id
from ext_demand d
join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id and e.deleted_at is null and e.resolved_at is null and not e.is_draft
     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join request_estimate_proposals p on p.tenant_id = d.tenant_id and p.element_id = d.element_id
     and p.base_low_cents is not distinct from d.estimate_low_cents and p.base_high_cents is not distinct from d.estimate_high_cents
where (d.estimate_low_cents is not null or d.estimate_high_cents is not null)
  and p.declined_at is null
  and not (d.estimate_verified_at is not null and d.estimate_verified_low_cents is not distinct from d.estimate_low_cents
           and d.estimate_verified_high_cents is not distinct from d.estimate_high_cents)
  and (p.element_id is not null and e.assignee_id = sqlc.arg(member_id)::uuid
       or e.id in (select ra.element_id from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
                   where ra.element_id is not null and r.key = any(sqlc.arg(roles)::text[])
                     and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)::uuid)))
order by e.updated_at, e.id limit 50;
