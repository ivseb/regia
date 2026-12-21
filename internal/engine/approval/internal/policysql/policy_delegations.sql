-- name: AbsenceDelegations :many
select d.id::text as id, d.from_member_id::text as from_member_id, fm.display_name as from_name, d.to_member_id::text as to_member_id, tm.display_name as to_name, d.scope,
	d.valid_from, d.valid_to, to_char(d.valid_from at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as from_date, to_char(d.valid_to at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as to_date,
	d.note, case when d.created_by is distinct from d.from_member_id then cb.display_name end as created_by, d.created_at,
	case when d.valid_to <= now() then 'past' when d.valid_from > now() then 'future' else 'active' end::text as status
from delegations d
join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
join members tm on tm.tenant_id = d.tenant_id and tm.id = d.to_member_id
left join members cb on cb.tenant_id = d.tenant_id and cb.id = d.created_by
where d.from_member_id = sqlc.arg(member_id) and d.valid_to > now() - interval '90 days'
order by d.valid_to <= now(), d.valid_from, d.id;

-- name: SubstitutingDelegations :many
select d.id::text as id, d.from_member_id::text as from_member_id, fm.display_name as from_name, d.to_member_id::text as to_member_id, tm.display_name as to_name, d.scope,
	d.valid_from, d.valid_to, to_char(d.valid_from at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as from_date, to_char(d.valid_to at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as to_date,
	d.note, case when d.created_by is distinct from d.from_member_id then cb.display_name end as created_by, d.created_at,
	case when d.valid_to <= now() then 'past' when d.valid_from > now() then 'future' else 'active' end::text as status
from delegations d
join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
join members tm on tm.tenant_id = d.tenant_id and tm.id = d.to_member_id
left join members cb on cb.tenant_id = d.tenant_id and cb.id = d.created_by
where d.to_member_id = sqlc.arg(member_id) and d.valid_to > now() - interval '90 days'
order by d.valid_to <= now(), d.valid_from, d.id;

-- name: DelegationByID :one
select d.id::text as id, d.from_member_id::text as from_member_id, fm.display_name as from_name, d.to_member_id::text as to_member_id, tm.display_name as to_name, d.scope,
	d.valid_from, d.valid_to, to_char(d.valid_from at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as from_date, to_char(d.valid_to at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as to_date,
	d.note, case when d.created_by is distinct from d.from_member_id then cb.display_name end as created_by, d.created_at,
	case when d.valid_to <= now() then 'past' when d.valid_from > now() then 'future' else 'active' end::text as status
from delegations d
join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
join members tm on tm.tenant_id = d.tenant_id and tm.id = d.to_member_id
left join members cb on cb.tenant_id = d.tenant_id and cb.id = d.created_by
where d.id = sqlc.arg(id);

-- name: MemberExists :one
select exists (select 1 from members where id = $1);

-- name: DelegationMember :one
select display_name, status, member_type from members where id = $1;

-- name: OverlapByFrom :one
select fm.display_name as from_name, tm.display_name as to_name,
	to_char(d.valid_from at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as from_date, to_char(d.valid_to at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as to_date
from delegations d
join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
join members tm on tm.tenant_id = d.tenant_id and tm.id = d.to_member_id
where d.valid_from < sqlc.arg(period_end)::timestamptz and d.valid_to > sqlc.arg(period_start)::timestamptz and d.valid_to > now() and d.from_member_id = sqlc.arg(from_member_id)
order by d.valid_from limit 1;

-- name: OverlapByPair :one
select fm.display_name as from_name, tm.display_name as to_name,
	to_char(d.valid_from at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as from_date, to_char(d.valid_to at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as to_date
from delegations d
join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
join members tm on tm.tenant_id = d.tenant_id and tm.id = d.to_member_id
where d.valid_from < sqlc.arg(period_end)::timestamptz and d.valid_to > sqlc.arg(period_start)::timestamptz and d.valid_to > now()
  and d.from_member_id = sqlc.arg(from_member_id) and d.to_member_id = sqlc.arg(to_member_id)
order by d.valid_from limit 1;

-- name: LockDelegations :exec
select pg_advisory_xact_lock(hashtextextended('regia.delegations:' || app_tenant()::text, 0));

-- name: SubstitutionsHeldBy :many
select fm.display_name, to_char(d.valid_from at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as from_date, to_char(d.valid_to at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as to_date
from delegations d join members fm on fm.tenant_id = d.tenant_id and fm.id = d.from_member_id
where d.to_member_id = sqlc.arg(member_id) and d.valid_from < sqlc.arg(period_end)::timestamptz and d.valid_to > sqlc.arg(period_start)::timestamptz and d.valid_to > now()
order by d.valid_from;

-- name: InsertDelegation :one
insert into delegations (tenant_id, from_member_id, to_member_id, scope, valid_from, valid_to, created_by, note)
values (app_tenant(), sqlc.arg(from_member_id), sqlc.arg(to_member_id), sqlc.arg(scope), greatest(sqlc.arg(first_day)::timestamptz, now()), sqlc.arg(valid_to), sqlc.narg(created_by)::uuid, sqlc.narg(note)::text)
returning id::text;

-- name: DelegationForRevoke :one
select d.from_member_id::text as from_member_id, d.to_member_id::text as to_member_id, d.scope, d.valid_from, d.valid_to,
	case when d.valid_to <= now() then 'past' when d.valid_from > now() then 'future' else 'active' end::text as status, m.display_name,
	to_char(d.valid_from at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as from_date, to_char(d.valid_to at time zone sqlc.arg(tz)::text, 'YYYY-MM-DD')::text as to_date
from delegations d join members m on m.tenant_id = d.tenant_id and m.id = d.from_member_id
where d.id = sqlc.arg(id) for update of d;

-- name: DeleteDelegation :exec
delete from delegations where id = $1;

-- name: EndDelegationNow :exec
update delegations set valid_to = greatest(now(), valid_from + interval '1 microsecond') where id = $1;

-- name: HasActiveSubstitution :one
select exists (select 1 from delegations d where d.to_member_id = $1
	and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to);

-- name: MemberDisplayName :one
select display_name from members where id = $1;
