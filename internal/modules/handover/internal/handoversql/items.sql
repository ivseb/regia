-- name: MemberName :one
select display_name from members where id = sqlc.arg(member_id)::uuid;

-- name: RoleItems :many
select e.id::text as id, coalesce(e.ref, '')::text as key, e.title, et.name as detail, r.key as role, r.name as role_name,
	(select count(*) from role_assignments x where x.tenant_id = s.tenant_id and x.element_id = s.element_id and x.role_id = s.role_id
	   and x.member_id is distinct from s.member_id)::int as others
from role_assignments s
join elements e on e.tenant_id = s.tenant_id and e.id = s.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
join roles r on r.tenant_id = s.tenant_id and r.id = s.role_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where s.member_id = sqlc.arg(member_id)::uuid and e.deleted_at is null and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
  and not (r.key = 'control_owner' and exists (select 1 from ext_control x where x.element_id = e.id and x.owner_id = sqlc.arg(member_id)::uuid))
order by et.name, sp.key, e.number, r.name;

-- name: ControlItems :many
select x.element_id::text as id, coalesce(e.ref, '')::text as key, e.title, ''::text as detail
from ext_control x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where x.owner_id = sqlc.arg(member_id)::uuid and e.deleted_at is null order by sp.key, e.number;

-- Passi in attesa di lei: per nome, o in un insieme o per ruolo di cui è rimasta l'unica.
-- name: ApprovalItems :many
select st.id::text as id, coalesce(e.ref, '')::text as key, coalesce(e.title, nullif(rq.title, ''), rq.subject)::text as title, st.ordinal::text as detail
from approval_steps st
join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
where st.decision = 'pending' and rq.status = 'pending'
  and (st.approver_member_id = sqlc.arg(member_id)::uuid or (st.approver_pool and not exists (
    select 1 from approval_step_members sm where sm.tenant_id = st.tenant_id and sm.step_id = st.id and sm.member_id <> sqlc.arg(member_id)::uuid)
    and exists (select 1 from approval_step_members sm where sm.tenant_id = st.tenant_id and sm.step_id = st.id and sm.member_id = sqlc.arg(member_id)::uuid))
    or (st.approver_role_key is not null
      and exists (select 1 from approval_step_assignees a where a.tenant_id = st.tenant_id and a.step_id = st.id and a.member_id = sqlc.arg(member_id)::uuid)
      and not exists (select 1 from approval_step_assignees a where a.tenant_id = st.tenant_id and a.step_id = st.id
        and (a.member_id <> sqlc.arg(member_id)::uuid or a.group_id is not null))))
order by rq.requested_at, st.ordinal;

-- Presidente, segretario e membri degli organi (non archiviati): la chiave è il ruolo, il dettaglio dice se il membro vota.
-- name: BodyItems :many
select b.id::text as id, x.role::text as key, b.name as title, x.detail::text as detail from governance_bodies b
join lateral (
  select 'chair' as role, '' as detail, 1 as ord where b.chair_id = sqlc.arg(member_id)::uuid
  union all select 'secretary', '', 2 where b.secretary_id = sqlc.arg(member_id)::uuid
  union all select 'member', case when m.voting then 'voting' else 'nonvoting' end, 3
    from governance_body_members m where m.tenant_id = b.tenant_id and m.body_id = b.id and m.member_id = sqlc.arg(member_id)::uuid
) x on true
where not b.archived order by lower(b.name), x.ord;

-- name: TeamItems :many
select id::text as id, ''::text as key, name as title, ''::text as detail from org_units where kind = 'team' and manager_id = sqlc.arg(member_id)::uuid and not archived order by lower(name);

-- name: SpaceItems :many
select id::text as id, key, name as title, kind::text as detail from spaces where lead_id = sqlc.arg(member_id)::uuid and not archived order by lower(name);

-- name: UnitItems :many
select id::text as id, coalesce(code, '')::text as key, name as title, kind::text as detail from org_units where kind <> 'team' and manager_id = sqlc.arg(member_id)::uuid and not archived order by lower(name);

-- Incarichi su un'unità dati di persona e ancora validi (non quelli che arrivano dall'IdP: li rifà la sincronizzazione).
-- name: AssignmentItems :many
select ra.id::text as id, ''::text as key, u.name as title, r.name as detail from role_assignments ra
join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.unit_id
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
where ra.member_id = sqlc.arg(member_id)::uuid and ra.revoked_at is null and ra.origin <> 'idp' and assignment_active(ra.valid_from, ra.expires_at)
order by lower(u.name), lower(r.name);

-- name: ConfigItems :many
select id::text as id, key, kind::text as title, area as detail
from config_assignments where member_id = sqlc.arg(member_id)::uuid order by area, kind, key;

-- Sostituzioni in corso o future in cui fa da sostituto: chi la nomina resterebbe scoperto.
-- name: DelegationItems :many
select d.id::text as id, ''::text as key, m.display_name as title, to_char(d.valid_to, 'YYYY-MM-DD')::text as detail
from delegations d join members m on m.tenant_id = d.tenant_id and m.id = d.from_member_id
where d.to_member_id = sqlc.arg(member_id)::uuid and d.valid_to > now() order by d.valid_from;
