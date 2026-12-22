-- name: ActiveTenantIDs :many
select id from tenants where status = 'active';

-- name: ExpiredRoleAssignments :many
-- Ruoli con la scadenza passata; le righe già prese da un altro giro si saltano.
select ra.id, ra.role_id, r.name as role_name, ra.member_id, ra.group_id, coalesce(m.display_name, g.name, u.name, '')::text as holder,
    ra.expiry_set_by
from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
left join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
left join groups g on g.tenant_id = ra.tenant_id and g.id = ra.group_id
left join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.holder_unit_id
where ra.expires_at is not null and ra.expires_at <= now() for update of ra skip locked;

-- name: DeleteRoleAssignment :exec
delete from role_assignments where id = $1;

-- name: ClearIdPGroupExpiry :exec
-- Nei gruppi governati dall'IdP la scadenza non vale: decide l'IdP.
update group_members gm set expires_at = null, expiry_set_by = null, expiry_reminded_at = null
where gm.expires_at is not null and exists (select 1 from idp_group_mappings x where x.group_id = gm.group_id);

-- name: ExpiredGroupMembers :many
select gm.group_id, g.name as group_name, gm.member_id, m.display_name as member_name, gm.expiry_set_by
from group_members gm join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
where gm.expires_at is not null and gm.expires_at <= now() for update of gm skip locked;

-- name: DeleteGroupMember :exec
delete from group_members where group_id = sqlc.arg(group_id) and member_id = sqlc.arg(member_id);

-- name: CountActiveAdmins :one
-- Amministratori attivi dell'organizzazione: una rimozione che li azzera si annulla.
select count(*) from members m
where m.status = 'active' and m.account_id is not null and (m.access_until is null or m.access_until > now())
  and exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
              where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'tenant.admin']
                and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id));

-- name: ExpiringSoon :many
-- Scadenze vicine non ancora segnalate: accesso della persona, ruolo, appartenenza a un gruppo.
select 'member'::text as kind, m.id as member_id, m.display_name as member_name, ''::text as role_name, ''::text as group_name,
       m.access_until as at, m.access_until_set_by as set_by, m.id::text as key1, ''::text as key2
from members m where m.access_until is not null and m.access_until_reminded_at is null and m.status = 'active'
  and m.access_until > now() and m.access_until <= now() + make_interval(days => sqlc.arg(days)::int)
union all
select 'role', m.id, m.display_name, r.name, '', ra.expires_at, ra.expiry_set_by, ra.id::text, ''
from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id
where ra.expires_at is not null and ra.expiry_reminded_at is null and ra.expires_at > now() and ra.expires_at <= now() + make_interval(days => sqlc.arg(days)::int)
union all
select 'group', m.id, m.display_name, '', g.name, gm.expires_at, gm.expiry_set_by, gm.group_id::text, gm.member_id::text
from group_members gm join groups g on g.tenant_id = gm.tenant_id and g.id = gm.group_id
join members m on m.tenant_id = gm.tenant_id and m.id = gm.member_id
where gm.expires_at is not null and gm.expiry_reminded_at is null and gm.expires_at > now() and gm.expires_at <= now() + make_interval(days => sqlc.arg(days)::int);

-- name: MarkMemberExpiryReminded :exec
update members set access_until_reminded_at = now() where id = $1;

-- name: MarkRoleExpiryReminded :exec
update role_assignments set expiry_reminded_at = now() where id = $1;

-- name: MarkGroupExpiryReminded :exec
update group_members set expiry_reminded_at = now() where group_id = sqlc.arg(group_id) and member_id = sqlc.arg(member_id);

-- name: ResolveIdPTodo :execrows
-- Le segnalazioni «da fare nell'IdP» si chiudono quando la persona non è più nel gruppo.
update access_review_items i set outcome = 'idp_done', outcome_code = 'idp_verified', outcome_at = now()
where i.outcome = 'idp_todo' and i.kind = 'group'
  and not exists (select 1 from group_members gm where gm.group_id = i.group_id and gm.member_id = i.member_id);

-- name: DueReminders :many
-- Revisori con voci da decidere e promemoria dovuto: ogni reminder_days giorni, ogni giorno negli ultimi due prima della scadenza.
select c.id as campaign_id, i.reviewer_id, count(*) as items
from access_campaigns c join access_review_items i on i.tenant_id = c.tenant_id and i.campaign_id = c.id
where c.status = 'open' and i.decision = 'pending' and i.reviewer_id is not null
  and (i.reminded_at is null
       or i.reminded_at < now() - make_interval(days => c.reminder_days)
       or (c.due_on is not null and c.due_on - current_date between 0 and 2 and i.reminded_at < now() - interval '20 hours'))
group by c.id, i.reviewer_id;

-- name: MarkReminded :exec
update access_review_items set reminded_at = now() where campaign_id = sqlc.arg(campaign_id) and reviewer_id = sqlc.arg(reviewer_id) and decision = 'pending';

-- name: NoticeOverdueCampaigns :many
-- Una volta sola per campagna scaduta con voci ancora da decidere.
update access_campaigns c set overdue_noticed_on = current_date
where c.status = 'open' and c.due_on is not null and c.due_on < current_date and c.overdue_noticed_on is null
  and exists (select 1 from access_review_items i where i.campaign_id = c.id and i.decision = 'pending')
returning c.id;
