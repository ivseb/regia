-- name: BodyQuorum :one
select b.name, coalesce(b.quorum, cardinality(v.ids)/2+1)::int as quorum, v.ids::text[] as ids
from governance_bodies b cross join lateral (select array(select e.member_id::text from body_effective_members(b.id) e join members m on m.id=e.member_id where e.voting and m.status='active') ids) v
where b.id = $1;

-- name: RoleSignerHolders :many
select l.ord::int as ord, h.member_id::text as member_id from roles ro
cross join lateral role_signer_levels(sqlc.narg(element_id)::uuid, ro.key) l
cross join lateral signer_holders(sqlc.narg(element_id)::uuid, ro.id, l.level, l.unit_id) h(member_id)
where ro.key = sqlc.arg(role_key)::text order by l.ord, 2;

-- name: SignersAmong :many
with direct as (select id from members where id::text = any(sqlc.arg(ids)::text[]) and status = 'active')
select m.id::text as id, m.display_name, (m.id in (select id from direct))::bool as direct
from members m where m.status = 'active' and (m.id in (select id from direct) or
	(sqlc.arg(with_substitutes)::bool and m.id in (select to_member_id from delegations where from_member_id in (select id from direct)
	and scope in ('all', 'approvals') and now() between valid_from and valid_to))) order by 2, 1;

-- name: DocumentSignatureSteps :many
select id::text from approval_steps where request_id = $1 and approver_role_key in ('doc_reviewer', 'doc_approver') order by ordinal;
