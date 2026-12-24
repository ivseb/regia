-- Parti della pagina di una richiesta nel portale. Le richieste arrivano già filtrate da chi chiama (vedi requests.sql).

-- name: Followers :many
select r.name as role, coalesce(m.display_name, g.name, '') as name, coalesce(m.email, '') as email, coalesce(sh.group_id::text, '') as group_id
from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = sqlc.arg(element_id)::uuid and r.key in ('demand_manager', 'project_manager', 'pmo', 'business_owner', 'sponsor')
order by array_position(array['project_manager', 'demand_manager', 'pmo', 'sponsor', 'business_owner'], r.key), 2;

-- name: FieldsWrittenByOthers :many
select f.field_key from (
    select distinct on (field_key) field_key, actor_id, removed from activities
    where element_id = sqlc.arg(element_id)::uuid and kind = 'field' and field_key like 'fields.%'
    order by field_key, created_at, id) f
where (f.removed is null or f.removed in ('null'::jsonb, '""'::jsonb)) and f.actor_id is distinct from sqlc.narg(reporter_id)::uuid
  and not exists (select 1 from activities a2 where a2.element_id = sqlc.arg(element_id)::uuid and a2.kind = 'field' and a2.field_key = f.field_key
    and a2.actor_id = sqlc.narg(reporter_id)::uuid);

-- name: SponsorState :one
select exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    where sh.element_id = sqlc.arg(element_id)::uuid and r.key = 'sponsor') as has_sponsor,
  coalesce((select m.display_name from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
    where sh.element_id = sqlc.arg(element_id)::uuid and r.key = 'demand_manager' order by m.display_name limit 1), '')::text as manager,
  coalesce((select g.name from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
    where sh.element_id = sqlc.arg(element_id)::uuid and r.key = 'demand_manager' order by g.name limit 1), '')::text as manager_group;

-- name: LastOutcome :one
select coalesce(a.removed->>'name', '')::text as from_state, coalesce(a.added->>'name', '')::text as to_state, coalesce(a.added->>'comment', '')::text as comment,
  coalesce(m.display_name, '')::text as by, a.created_at
from activities a left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
where a.element_id = sqlc.arg(element_id) and a.kind = 'state'
order by a.created_at desc, (a.added->>'name' = sqlc.arg(state)::text) desc, a.id desc limit 1;

-- name: DeliveredProject :one
select coalesce(pj.ref, '')::text as key, pj.title from project_requests pr
join elements pj on pj.tenant_id = pr.tenant_id and pj.id = pr.project_id and pj.deleted_at is null
  and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
left join options o on o.tenant_id = pj.tenant_id and o.id = pj.state_id
where pr.request_id = $1
order by (coalesce(o.category, '') = 'cancelled'), pr.carries_request_scope desc, pr.created_at, pr.project_id limit 1;

-- name: DeliveredRelease :one
select r.version, r.released_at from changes c
join releases r on r.tenant_id = c.tenant_id and r.change_id = c.id
join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id and en.is_production
where c.request_element_id = sqlc.arg(request_id)::uuid order by r.released_at desc limit 1;

-- name: ContinuationComments :many
select c.body_text from comments c where c.element_id = $1 and c.deleted_at is null and not c.visibility_limited
and c.body_text ~* '(ripropost|ripres[ao]|riprend|continua in|sostituit)' order by c.created_at desc limit 5;

-- name: PhaseEntries :many
select a.added->>'name' as name, max(a.created_at) as entered_at from activities a
where a.element_id = $1 and a.kind = 'state' and coalesce(a.added->>'name', '') <> '' group by 1;

-- name: GroupContacts :many
select m.display_name as name, coalesce(m.email, '') as email from group_effective_members(sqlc.arg(group_id)::uuid) gm(member_id)
join members m on m.id = gm.member_id and m.status = 'active' and m.member_type = 'standard'
where not exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin'] and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id))
order by m.display_name limit sqlc.arg(max_rows)::int;

-- name: GroupContactsAny :many
select m.display_name as name, coalesce(m.email, '') as email from group_effective_members(sqlc.arg(group_id)::uuid) gm(member_id)
join members m on m.id = gm.member_id and m.status = 'active' and m.member_type = 'standard'
order by m.display_name limit sqlc.arg(max_rows)::int;

-- name: LastStateChange :one
select coalesce(a.added->>'comment', '')::text as comment, coalesce(a.removed->>'name', '')::text as from_state, coalesce(a.added->>'name', '')::text as to_state,
  coalesce(m.display_name, '')::text as by, a.created_at, coalesce(a.actor_id::text, '')::text as actor_id
from activities a left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
where a.element_id = $1 and a.kind = 'state' order by a.created_at desc, a.id desc limit 1;

-- name: RequestDocs :many
select de.title as name, coalesce(pj.ref, '') as project, coalesce(ph.name, '') as phase, d.status,
       (coalesce(d.author_member_id = sqlc.arg(member_id)::uuid, false) or coalesce(d.author_group_id in (select member_groups(sqlc.arg(member_id)::uuid)), false))::bool as author,
       exists (select 1 from role_assignments sh join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
         where sh.element_id = d.kb_page_id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid)) as approver,
       coalesce(pe.ref, '') as page_key, coalesce(po.name, '') as page_state, coalesce(po.category, '') as page_category
from ext_deliverable d
join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null
join elements pj on pj.tenant_id = d.tenant_id and pj.id = d.project_id and pj.deleted_at is null
  and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
left join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id and pe.deleted_at is null
left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
where d.internal and d.status <> 'cancelled'
  -- un progetto chiuso o annullato non chiede più i documenti ancora da scrivere
  and not (d.status = 'pending' and pj.resolved_at is not null)
  and (d.project_id = sqlc.arg(request_id) or d.project_id in (select pr.project_id from project_requests pr where pr.request_id = sqlc.arg(request_id)))
  and (d.author_member_id = sqlc.arg(member_id)::uuid or d.author_group_id in (select member_groups(sqlc.arg(member_id)::uuid))
       or exists (select 1 from role_assignments sh join roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
         where sh.element_id = d.kb_page_id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid)))
order by ph.ordinal nulls last, de.number;
