-- name: ListCampaigns :many
select c.id::text as id, c.name, c.version, c.due_date, c.status, c.reopen_on_approval, c.renew_days, c.remind_days,
       coalesce(u.display_name, '')::text as created_by, c.created_at, c.closed_at, c.manual_reminded_at as reminded_at,
       coalesce(c.due_date < current_date, false)::bool as late,
       (select count(*) from kb_read_targets t join members m on m.tenant_id = t.tenant_id and m.id = t.member_id and m.status = 'active'
         where t.campaign_id = c.id)::int as total,
       (select count(*) from kb_read_targets t join members m on m.tenant_id = t.tenant_id and m.id = t.member_id and m.status = 'active'
         where t.campaign_id = c.id and exists (select 1 from kb_read_confirms f where f.campaign_id = c.id and f.member_id = t.member_id and f.version = c.version))::int as confirmed
from kb_read_campaigns c
left join members u on u.tenant_id = c.tenant_id and u.id = c.created_by
where c.page_id = sqlc.arg(page_id)::uuid
order by (c.status = 'active') desc, c.created_at desc limit sqlc.arg(max_rows);

-- name: CampaignAudience :many
select a.kind, a.ref_id::text as id,
       coalesce(case a.kind when 'member' then (select display_name from members where id = a.ref_id)
                            when 'group' then (select name from groups where id = a.ref_id)
                            else (select name from roles where id = a.ref_id) end, '(eliminato)')::text as name
from kb_read_audience a where a.campaign_id = sqlc.arg(campaign_id)::uuid order by a.kind, 3;

-- name: CampaignReaders :many
select m.id::text as member_id, m.display_name as name,
       case when true then (select max(f.version) from kb_read_confirms f where f.campaign_id = sqlc.arg(campaign_id)::uuid and f.member_id = m.id) end as confirmed_version,
       case when true then (select max(f.confirmed_at) from kb_read_confirms f where f.campaign_id = sqlc.arg(campaign_id)::uuid and f.member_id = m.id) end as confirmed_at
from kb_read_targets t
join members m on m.tenant_id = t.tenant_id and m.id = t.member_id and m.status = 'active'
where t.campaign_id = sqlc.arg(campaign_id)::uuid
order by m.display_name;

-- name: ResolveAudience :many
with aud as (select kind, ref_id from unnest(sqlc.arg(kinds)::text[], sqlc.arg(ref_ids)::uuid[]) as a(kind, ref_id)),
people as (
	select ref_id as member_id from aud where kind = 'member'
	union
	select e from aud cross join lateral group_effective_members(aud.ref_id) as e where aud.kind = 'group'
	union
	select ra.member_id from aud join role_assignments ra on ra.role_id = aud.ref_id and ((ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null) or ra.space_id = sqlc.arg(space_id)::uuid)
	 where aud.kind = 'role' and ra.member_id is not null
	union
	select e from aud join role_assignments ra on ra.role_id = aud.ref_id and ((ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null) or ra.space_id = sqlc.arg(space_id)::uuid)
	 cross join lateral group_effective_members(ra.group_id) as e where aud.kind = 'role' and ra.group_id is not null
)
select m.id::text as id, m.display_name as name from people p
join members m on m.id = p.member_id and m.status = 'active' and m.member_type <> 'requester'
order by m.display_name;

-- name: AddCampaignTargets :many
insert into kb_read_targets (tenant_id, campaign_id, member_id)
select app_tenant(), sqlc.arg(campaign_id)::uuid, m from unnest(sqlc.arg(member_ids)::uuid[]) m
on conflict do nothing returning member_id::text as member_id;

-- name: DeleteCampaignTargetsNotIn :exec
delete from kb_read_targets where campaign_id = sqlc.arg(campaign_id)::uuid and not (member_id = any(sqlc.arg(member_ids)::uuid[]));

-- name: ClearCampaignAudience :exec
delete from kb_read_audience where campaign_id = sqlc.arg(campaign_id)::uuid;

-- name: AddCampaignAudience :exec
insert into kb_read_audience (tenant_id, campaign_id, kind, ref_id) values (app_tenant(), sqlc.arg(campaign_id)::uuid, sqlc.arg(kind)::text, sqlc.arg(ref_id)::uuid) on conflict do nothing;

-- name: CountCampaigns :one
select count(*) from kb_read_campaigns where page_id = sqlc.arg(page_id)::uuid;

-- name: InsertCampaign :exec
insert into kb_read_campaigns (tenant_id, id, page_id, name, version, due_date, reopen_on_approval, renew_days, remind_days, created_by)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(page_id)::uuid, sqlc.arg(name)::text, sqlc.arg(version)::int, sqlc.narg(due_date)::date,
  sqlc.arg(reopen_on_approval)::bool, sqlc.arg(renew_days)::int, sqlc.arg(remind_days)::int, sqlc.narg(created_by)::uuid);

-- name: LockCampaign :one
select id::text as id, page_id::text as page_id, name, status, version, due_date, reopen_on_approval
from kb_read_campaigns where id = sqlc.arg(id)::uuid for update;

-- name: RenameCampaign :exec
update kb_read_campaigns set name = sqlc.arg(name)::text where id = sqlc.arg(id)::uuid;

-- name: SetCampaignDue :exec
update kb_read_campaigns set due_date = sqlc.narg(due_date)::date, reminded_for = null, overdue_reminded_on = null where id = sqlc.arg(id)::uuid;

-- name: SetCampaignVersion :exec
update kb_read_campaigns set version = sqlc.arg(version)::int where id = sqlc.arg(id)::uuid;

-- name: SetCampaignReopen :exec
update kb_read_campaigns set reopen_on_approval = sqlc.arg(reopen)::bool where id = sqlc.arg(id)::uuid;

-- name: SetCampaignRenewDays :exec
update kb_read_campaigns set renew_days = sqlc.arg(renew_days)::int where id = sqlc.arg(id)::uuid;

-- name: SetCampaignRemindDays :exec
update kb_read_campaigns set remind_days = sqlc.arg(remind_days)::int, reminded_for = null where id = sqlc.arg(id)::uuid;

-- name: CloseCampaign :exec
update kb_read_campaigns set status = 'closed', closed_at = now() where id = sqlc.arg(id)::uuid;

-- name: ReactivateCampaign :exec
update kb_read_campaigns set status = 'active', closed_at = null, reminded_for = null, overdue_reminded_on = null where id = sqlc.arg(id)::uuid;
