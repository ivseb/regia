-- name: ListFollowers :many
with f as (
	select x.member_id from (
		select w.member_id from watchers w where w.element_id = sqlc.arg(element_id)::uuid and not w.muted
		union
		select e.reporter_id from elements e where e.id = sqlc.arg(element_id)::uuid and e.reporter_id is not null
		union
		select sh.member_id from role_assignments sh where sh.element_id = sqlc.arg(element_id)::uuid and sh.member_id is not null
			and assignment_active(sh.valid_from, sh.expires_at)
		union
		select gm.member_id from role_assignments sh, lateral group_effective_members(sh.group_id) gm(member_id)
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
		union
		select um.member_id from role_assignments sh
		join unit_members um on um.tenant_id = sh.tenant_id and um.unit_id = sh.holder_unit_id
			and (um.valid_to is null or um.valid_to >= current_date)
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
		union
		select u.manager_id from role_assignments sh
		join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id and u.manager_id is not null and not u.archived
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
	) x
	where not exists (select 1 from watchers w where w.element_id = sqlc.arg(element_id)::uuid and w.member_id = x.member_id and w.muted)
)
select m.id::text as member_id, m.display_name,
       case when exists (select 1 from watchers w where w.element_id = sqlc.arg(element_id)::uuid and w.member_id = m.id and not w.muted) then 'watcher'
            when exists (select 1 from elements e where e.id = sqlc.arg(element_id)::uuid and e.reporter_id = m.id) then 'reporter'
            else 'stakeholder' end as reason
from f join members m on m.id = f.member_id and m.status = 'active'
order by lower(m.display_name), m.id limit 200;

-- name: MemberCanRead :one
select exists (select 1 from members m where m.id = sqlc.arg(member_id)::uuid and m.status = 'active' and
(program_notice_allowed(sqlc.arg(element_id)::uuid,m.id) and conf_can_see((select e.confidential_root_id from elements e where e.id = sqlc.arg(element_id)::uuid), m.id)
  and (element_space_read(sqlc.arg(element_id)::uuid, m.id) = 1 or element_space_read(sqlc.arg(element_id)::uuid, m.id) = 0 and (
	exists (select 1 from role_assignments ra
		join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
		  and assignment_active(ra.valid_from, ra.expires_at)
		  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
		  and ro.permissions && array['*', 'element.read'])
	or exists (select 1 from elements e where e.id = sqlc.arg(element_id)::uuid and e.reporter_id = m.id)
	or element_assigned(sqlc.arg(element_id)::uuid, m.id)))));

-- name: EmitToRecipients :many
with cand as (
	select unnest(sqlc.arg(members)::uuid[]) as member_id
	union
	select gm.member_id from unnest(sqlc.arg(groups)::uuid[]) g(id), lateral group_effective_members(g.id) gm(member_id)
	union
	select bm.member_id from unnest(sqlc.arg(bodies)::uuid[]) b(id), lateral body_effective_members(b.id) bm where bm.voting
	union
	select f.member_id from (
	select x.member_id from (
		select w.member_id from watchers w where w.element_id = sqlc.arg(element_id)::uuid and not w.muted
		union
		select e.reporter_id from elements e where e.id = sqlc.arg(element_id)::uuid and e.reporter_id is not null
		union
		select sh.member_id from role_assignments sh where sh.element_id = sqlc.arg(element_id)::uuid and sh.member_id is not null
			and assignment_active(sh.valid_from, sh.expires_at)
		union
		select gm.member_id from role_assignments sh, lateral group_effective_members(sh.group_id) gm(member_id)
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
		union
		select um.member_id from role_assignments sh
		join unit_members um on um.tenant_id = sh.tenant_id and um.unit_id = sh.holder_unit_id
			and (um.valid_to is null or um.valid_to >= current_date)
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
		union
		select u.manager_id from role_assignments sh
		join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id and u.manager_id is not null and not u.archived
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
	) x
	where not exists (select 1 from watchers w where w.element_id = sqlc.arg(element_id)::uuid and w.member_id = x.member_id and w.muted)
	) f where sqlc.arg(followers)::boolean
),
rcpt as (
	select distinct m.id as member_id
	from cand c
	join members m on m.id = c.member_id and m.status = 'active'
	left join notification_prefs p on p.member_id = m.id
	where m.id is distinct from sqlc.narg(actor_id)::uuid
	  and not (m.id = any(sqlc.arg(exclude)::uuid[]))
	  and (sqlc.arg(kind)::text = 'org' or not (sqlc.arg(kind)::text = any(coalesce(p.muted_kinds, '{}'))))
	  and not (sqlc.arg(kind)::text = any(sqlc.arg(informational)::text[]) and exists (select 1 from notification_silences z where z.member_id = m.id and z.element_id = sqlc.arg(element_id)::uuid))
	  and (program_notice_allowed(sqlc.arg(element_id)::uuid,m.id) and conf_can_see((select e.confidential_root_id from elements e where e.id = sqlc.arg(element_id)::uuid), m.id)
  and (element_space_read(sqlc.arg(element_id)::uuid, m.id) = 1 or element_space_read(sqlc.arg(element_id)::uuid, m.id) = 0 and (
	exists (select 1 from role_assignments ra
		join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
		  and assignment_active(ra.valid_from, ra.expires_at)
		  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
		  and ro.permissions && array['*', 'element.read'])
	or exists (select 1 from elements e where e.id = sqlc.arg(element_id)::uuid and e.reporter_id = m.id)
	or element_assigned(sqlc.arg(element_id)::uuid, m.id))))
),
ins as (
	insert into notifications (tenant_id, member_id, element_id, actor_id, kind, payload)
	select app_tenant(), member_id, sqlc.arg(element_id)::uuid, sqlc.narg(actor_id)::uuid, sqlc.arg(kind)::text, sqlc.arg(payload)::jsonb from rcpt
	returning id, member_id
),
mail as (
	insert into outbox_events (tenant_id, kind, payload)
	select app_tenant(), 'notification.email', jsonb_build_object('notification_id', ins.id, 'member_id', ins.member_id)
	from ins left join notification_prefs p on p.member_id = ins.member_id
	where sqlc.arg(email_enabled)::boolean and sqlc.arg(with_email)::boolean and not (sqlc.arg(kind)::text = any(coalesce(p.email_muted_kinds, '{}')))
	returning 1
)
select member_id::text from ins;

-- name: EmitDirect :many
with rcpt as (
	select m.id as member_id from members m left join notification_prefs p on p.member_id = m.id
	where m.id = any(sqlc.arg(members)::uuid[]) and m.status = 'active' and not (sqlc.arg(kind)::text = any(coalesce(p.muted_kinds, '{}')))
),
ins as (
	insert into notifications (tenant_id, member_id, kind, payload)
	select app_tenant(), member_id, sqlc.arg(kind)::text, sqlc.arg(payload)::jsonb from rcpt returning id, member_id
),
mail as (
	insert into outbox_events (tenant_id, kind, payload)
	select app_tenant(), 'notification.email', jsonb_build_object('notification_id', ins.id, 'member_id', ins.member_id)
	from ins left join notification_prefs p on p.member_id = ins.member_id
	where sqlc.arg(email_enabled)::boolean and not (sqlc.arg(kind)::text = any(coalesce(p.email_muted_kinds, '{}')))
	returning 1
)
select member_id::text from ins;

-- name: MeetingRecipients :many
with who as (
	select a.member_id from meeting_attendance a where a.meeting_id = sqlc.arg(meeting_id)::uuid
	union
	select b.chair_id from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id where m.id = sqlc.arg(meeting_id)::uuid
	union
	select b.secretary_id from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id where m.id = sqlc.arg(meeting_id)::uuid
),
rcpt as (
	select m.id as member_id from who join members m on m.id = who.member_id and m.status = 'active'
	left join notification_prefs p on p.member_id = m.id
	where m.id is distinct from sqlc.narg(actor_id)::uuid and not (sqlc.arg(kind)::text = any(coalesce(p.muted_kinds, '{}')))
),
ins as (
	insert into notifications (tenant_id, member_id, actor_id, kind, payload)
	select app_tenant(), member_id, sqlc.narg(actor_id)::uuid, sqlc.arg(kind)::text, sqlc.arg(payload)::jsonb from rcpt returning id, member_id
),
mail as (
	insert into outbox_events (tenant_id, kind, payload)
	select app_tenant(), 'notification.email', jsonb_build_object('notification_id', ins.id, 'member_id', ins.member_id)
	from ins left join notification_prefs p on p.member_id = ins.member_id
	where sqlc.arg(email_enabled)::boolean and not (sqlc.arg(kind)::text = any(coalesce(p.email_muted_kinds, '{}')))
	returning 1
)
select member_id::text from ins;

-- name: PhaseComment :one
select coalesce(a.added->>'comment', '')::text as comment from activities a
where a.element_id = sqlc.arg(element_id) and a.kind = 'state' and lower(a.added->>'name') = lower(sqlc.arg(phase)::text)
  and a.created_at = now()
order by a.id desc limit 1;

-- name: LooseApprovalTitle :one
select title from approval_requests where id::text = $1;

-- name: LooseApprovalRecipients :many
select distinct c.member_id::text from (
	select unnest(sqlc.arg(members)::uuid[]) as member_id
	union
	select gm.member_id from unnest(sqlc.arg(groups)::uuid[]) g(id), lateral group_effective_members(g.id) gm(member_id)
	union
	select bm.member_id from unnest(sqlc.arg(bodies)::uuid[]) b(id), lateral body_effective_members(b.id) bm where bm.voting
) c where c.member_id is distinct from sqlc.narg(actor_id)::uuid and not (c.member_id = any(sqlc.arg(exclude)::uuid[]));

-- name: ActiveApprovalStep :one
select case when true then (select min(ordinal) from approval_steps where request_id = rq.id and decision = 'pending') end as active,
	coalesce(rq.element_id::text, '')::text as element_id, rq.stage
from approval_requests rq where rq.id = $1 and rq.status = 'pending';

-- name: ActiveStepRecipients :many
with a as (
	select a.member_id, a.group_id, a.body_id from approval_step_assignees a
	join approval_steps s on s.tenant_id = a.tenant_id and s.id = a.step_id
	where s.request_id = sqlc.arg(request_id) and s.ordinal = sqlc.arg(ordinal) and s.decision = 'pending'
),
who as (
	select member_id from a where member_id is not null
	union
	select gm.member_id from a, lateral group_effective_members(a.group_id) gm(member_id)
	union
	select bm.member_id from a, lateral body_effective_members(a.body_id) bm where bm.voting
)
select member_id::text from who
union
select d.to_member_id::text from delegations d
where d.from_member_id in (select member_id from who) and d.scope in ('approvals', 'all')
  and now() between d.valid_from and d.valid_to;

-- name: ActiveAdmins :many
select m.id::text from members m
where m.status = 'active' and m.member_type = 'standard'
  and exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.permissions && array['*', 'tenant.admin']
	  and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))));

-- name: MemberName :one
select display_name from members where id = $1;

-- name: MergeTimesheetSubmitted :many
update notifications n set created_at = now(),
  payload = n.payload || jsonb_build_object('weeks', x.arr, 'count', jsonb_array_length(x.arr), 'week', sqlc.arg(week)::text)
from (select o.id, (select coalesce(jsonb_agg(distinct v), '[]'::jsonb)
                    from jsonb_array_elements_text(coalesce(o.payload->'weeks', '[]'::jsonb) || to_jsonb(sqlc.arg(week)::text)) v) as arr
      from notifications o
      where o.kind = sqlc.arg(kind) and o.read_at is null and o.member_id = any(sqlc.arg(approvers)::uuid[])
        and o.payload->>'event' = 'submitted' and o.payload->>'member_id' = sqlc.arg(member_id)::text) x
where n.id = x.id
returning n.member_id::text;
