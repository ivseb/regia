-- name: ClearControl :exec
update kb_pages set controlled = false, review_months = null, next_review = null where element_id = sqlc.arg(page_id)::uuid;

-- name: ResetElementProcess :exec
update elements set process_version_id = null, state_id = null, version = version + 1 where id = sqlc.arg(id)::uuid;

-- name: DeleteControlRoles :exec
delete from role_assignments sh using roles r
where r.tenant_id = sh.tenant_id and r.id = sh.role_id and sh.element_id = sqlc.arg(element_id)::uuid and r.key in (sqlc.arg(reviewer_key)::text, sqlc.arg(approver_key)::text);

-- name: ActiveMemberExists :one
select exists (select 1 from members where id::text = sqlc.arg(member_id)::text and status = 'active')::bool as present;

-- name: EnableControl :exec
update kb_pages set controlled = true, review_months = sqlc.narg(review_months)::int,
	next_review = case when sqlc.narg(review_months)::int is null then null
	                   when approved_version is not null and review_months is distinct from sqlc.narg(review_months)::int
	                        then (current_date + make_interval(months => sqlc.narg(review_months)::int))::date
	                   else next_review end
where element_id = sqlc.arg(page_id)::uuid;

-- name: DeleteRoleHoldersNotIn :exec
delete from role_assignments sh using roles r
where r.tenant_id = sh.tenant_id and r.id = sh.role_id and sh.element_id = sqlc.arg(element_id)::uuid and r.key = sqlc.arg(role_key)::text
  and (sh.member_id is null or not (sh.member_id::text = any(sqlc.arg(members)::text[])));

-- name: MemberCanRead :one
select (exists (select 1 from members where id::text = sqlc.arg(member_id)::text and status = 'active') and (
	space_access(sqlc.arg(space_id)::uuid, sqlc.arg(member_id)::text::uuid) && array['*', 'element.read', 'element.write']
	or (not space_restricted(sqlc.arg(space_id)::uuid) and exists (
		select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and r.permissions && array['*', 'element.read']
		  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)::text::uuid)))))::bool as allowed;

-- name: ScheduleNextReview :one
update kb_pages set next_review = (current_date + make_interval(months => review_months))::date, reminded_for = null
where element_id = sqlc.arg(page_id)::uuid returning next_review::date as next_review;

-- name: ActiveTenants :many
select id::text from tenants where status = 'active';

-- name: DueReviews :many
select k.element_id::text as element_id, k.next_review::date as next_review, coalesce(e.reporter_id::text, '')::text as owner
from kb_pages k
join elements e on e.tenant_id = k.tenant_id and e.id = k.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'done'
where k.controlled and k.next_review is not null and k.next_review - sqlc.arg(days)::int <= current_date
  and k.reminded_for is distinct from k.next_review
for update of k skip locked;

-- name: ApproverHolders :many
select coalesce(sh.member_id::text, '')::text as member_id, coalesce(sh.group_id::text, '')::text as group_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)::text
where sh.element_id = sqlc.arg(element_id)::uuid;

-- name: MarkReminded :exec
update kb_pages set reminded_for = next_review where element_id = sqlc.arg(page_id)::uuid;
