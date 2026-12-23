-- Le richieste che la persona vede nel portale. «Mine» (segnalatore o richiedente) e «involved» (anche sponsor o referente
-- di business, di sola lettura) sono i criteri di visibilità del portale: ogni query che li usa li riporta uguali.

-- name: MyRequests :many
select e.id::text as id, coalesce(e.ref, '') as key, e.title, t.name as type_name, t.key as type_key, coalesce(o.name, '') as phase, coalesce(o.category, '') as category,
       (select count(*) from comments c where c.element_id = e.id and c.deleted_at is null) as comments,
       (coalesce(o.category = 'todo' and (select coalesce(a.removed->>'name', '') <> '' and a.added->>'name' = o.name and a.actor_id is distinct from sqlc.arg(member_id)::uuid
         from activities a where a.element_id = e.id and a.kind = 'state' order by a.created_at desc, a.id desc limit 1), false))::bool as returned,
       e.created_at, e.updated_at,
       exists (select 1 from clarifications cl where cl.element_id = e.id and cl.kind = 'ask' and cl.answered_at is null) as asked,
       case when (e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid)) then '' else coalesce((select string_agg(distinct r3.name, ', ' order by r3.name) from role_assignments sh3
         join roles r3 on r3.tenant_id = sh3.tenant_id and r3.id = sh3.role_id and r3.key in ('sponsor', 'business_owner')
         where sh3.element_id = e.id and assignment_held(sh3.member_id, sh3.group_id, sh3.holder_unit_id, sqlc.arg(member_id)::uuid)), '') end as role
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and ((e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid)) or exists (select 1 from role_assignments sh2
	join roles r2 on r2.tenant_id = sh2.tenant_id and r2.id = sh2.role_id and r2.key in ('sponsor', 'business_owner')
	where sh2.element_id = e.id and assignment_held(sh2.member_id, sh2.group_id, sh2.holder_unit_id, sqlc.arg(member_id)::uuid)))
order by e.updated_at desc limit 200;

-- name: IsMineInPortal :one
select exists (select 1 from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = sqlc.arg(element_id) and t.portal_enabled and (e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid)));

-- name: ReadOnlyRole :one
select coalesce(string_agg(distinct r.name, ', ' order by r.name), '')::text as role from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key in ('sponsor', 'business_owner')
join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
where sh.element_id = sqlc.arg(element_id)::uuid and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid);

-- name: DecidesOnRequest :one
select exists (select 1 from approval_requests rq
join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id
where rq.element_id = sqlc.arg(element_id)::uuid
  and (st.decided_by = sqlc.arg(member_id)::uuid or exists (select 1 from approval_step_assignees a where a.step_id = st.id
    and (a.member_id = sqlc.arg(member_id)::uuid or a.group_id in (select member_groups(sqlc.arg(member_id)::uuid))))));

-- name: ContinuationTarget :one
select e.ref, e.title from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
where e.ref = sqlc.arg(ref)::text and e.deleted_at is null and not e.is_draft and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and ((e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid)) or exists (select 1 from role_assignments sh2
	join roles r2 on r2.tenant_id = sh2.tenant_id and r2.id = sh2.role_id and r2.key in ('sponsor', 'business_owner')
	where sh2.element_id = e.id and assignment_held(sh2.member_id, sh2.group_id, sh2.holder_unit_id, sqlc.arg(member_id)::uuid)));

-- name: SimilarRequests :many
select coalesce(e.ref, '') as key, e.title, coalesce(o.name, '') as phase, ((e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid)))::bool as mine
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
  and ((e.reporter_id = sqlc.arg(member_id)::uuid or exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid)) or sqlc.arg(can_read)::boolean)
  and (select count(*) from unnest(sqlc.arg(words)::text[]) w where position(w in lower(e.title)) > 0) >= sqlc.arg(need)::int
order by (select count(*) from unnest(sqlc.arg(words)::text[]) w where position(w in lower(e.title)) > 0) desc, e.updated_at desc
limit 5;

-- name: UnreadableSimilarExists :one
-- Dice solo se c'è: le richieste riservate e gli spazi ad accesso ristretto restano fuori, perché anche la loro esistenza lo è.
select exists (select 1
from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and e.confidential_root_id is null and coalesce(sp.settings ->> 'access', '') <> 'restricted'
  and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
  and e.reporter_id is distinct from sqlc.arg(member_id)::uuid and not exists (select 1 from role_assignments sh
	join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = sqlc.arg(member_id)::uuid)
  and (select count(*) from unnest(sqlc.arg(words)::text[]) w where position(w in lower(e.title)) > 0) >= sqlc.arg(need)::int)::bool;
