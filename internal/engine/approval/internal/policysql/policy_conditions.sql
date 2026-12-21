-- name: InsertCondition :exec
insert into approval_conditions (tenant_id, request_id, step_id, ordinal, text, owner_id, due_date, created_by)
values (app_tenant(), sqlc.arg(request_id), sqlc.arg(step_id), sqlc.arg(ordinal), sqlc.arg(text), sqlc.narg(owner_id)::uuid, sqlc.narg(due_date)::text::date, sqlc.narg(created_by)::uuid);

-- name: ConditionsOfElement :many
select c.id::text as id, c.request_id::text as request_id, c.step_id::text as step_id, c.ordinal, c.text, c.owner_id as owner_id, o.display_name as owner, (case when c.due_date is not null then to_char(c.due_date, 'YYYY-MM-DD') end) as due,
	coalesce(c.status = 'open' and c.due_date < current_date, false)::bool as late, c.status, c.met_at, mb.display_name as met_by, c.met_note, d.display_name as decided_by,
	coalesce(c.owner_id::text, '')::text as owner_key, coalesce(st.decided_by::text, '')::text as decider_key
from approval_conditions c
join approval_steps st on st.tenant_id = c.tenant_id and st.id = c.step_id
left join members o on o.tenant_id = c.tenant_id and o.id = c.owner_id
left join members mb on mb.tenant_id = c.tenant_id and mb.id = c.met_by
left join members d on d.tenant_id = c.tenant_id and d.id = st.decided_by
join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
where rq.element_id = $1 order by rq.requested_at desc, c.ordinal;

-- name: ConditionByID :one
select c.id::text as id, c.request_id::text as request_id, c.step_id::text as step_id, c.ordinal, c.text, c.owner_id as owner_id, o.display_name as owner, (case when c.due_date is not null then to_char(c.due_date, 'YYYY-MM-DD') end) as due,
	coalesce(c.status = 'open' and c.due_date < current_date, false)::bool as late, c.status, c.met_at, mb.display_name as met_by, c.met_note, d.display_name as decided_by,
	coalesce(c.owner_id::text, '')::text as owner_key, coalesce(st.decided_by::text, '')::text as decider_key
from approval_conditions c
join approval_steps st on st.tenant_id = c.tenant_id and st.id = c.step_id
left join members o on o.tenant_id = c.tenant_id and o.id = c.owner_id
left join members mb on mb.tenant_id = c.tenant_id and mb.id = c.met_by
left join members d on d.tenant_id = c.tenant_id and d.id = st.decided_by
where c.id = $1;

-- name: ConditionElementForUpdate :one
select rq.element_id::text from approval_conditions c
join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
where c.id = $1 for update of c;

-- name: SetConditionOwner :exec
update approval_conditions set owner_id = $2 where id = $1;

-- name: SetConditionDue :exec
update approval_conditions set due_date = sqlc.narg(due_date)::text::date where id = sqlc.arg(id);

-- name: MarkConditionMet :exec
update approval_conditions set status = 'met', met_at = now(), met_by = sqlc.narg(met_by)::uuid, met_note = sqlc.narg(note)::text where id = sqlc.arg(id);

-- name: ReopenCondition :exec
update approval_conditions set status = 'open', met_at = null, met_by = null, met_note = null where id = $1;

-- name: OpenConditionsOf :many
select c.id::text as id, c.text, (case when c.due_date is not null then to_char(c.due_date, 'YYYY-MM-DD') end) as due, coalesce(c.due_date < current_date, false)::bool as late,
	e.ref as element_key, e.title, rq.stage, d.display_name as decided_by
from approval_conditions c
join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
join approval_steps st on st.tenant_id = c.tenant_id and st.id = c.step_id
join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join members d on d.tenant_id = st.tenant_id and d.id = st.decided_by
where c.owner_id = sqlc.arg(member_id)::uuid and c.status = 'open'
order by c.due_date nulls last, c.created_at limit sqlc.arg(max_rows)::int;
