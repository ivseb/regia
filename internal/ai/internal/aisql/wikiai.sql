-- name: MemberBackgroundProfile :one
select coalesce(m.account_id::text, '')::text as account_id, m.status, coalesce(m.locale, t.default_locale, 'it')::text as locale
from members m join tenants t on t.id = m.tenant_id where m.id = $1;

-- name: MemberTenantPermissions :many
select distinct unnest(r.permissions)::text as permission from role_assignments ra
	join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
	where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
		and assignment_active(ra.valid_from, ra.expires_at)
		and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, sqlc.arg(member_id)::uuid);

-- name: WikiSourceElements :many
select e.id::text as id from elements e
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
  and (e.created_by = sqlc.arg(member_id)::uuid or exists (select 1 from watchers w where w.element_id = e.id and w.member_id = sqlc.arg(member_id)::uuid and not w.muted))
  and (sqlc.narg(since)::timestamptz is null or e.updated_at > sqlc.narg(since)::timestamptz)
order by e.updated_at desc limit 60;

-- name: WikiSourceMessages :many
select c.title, m.role, m.content->>'text' as text, m.created_at from ai_conversations c
	join ai_messages m on m.conversation_id = c.id
	where c.member_id = sqlc.arg(member_id) and (sqlc.narg(since)::timestamptz is null or m.created_at > sqlc.narg(since)::timestamptz)
	order by m.created_at desc limit 12;

-- name: DueWikiMembers :many
select w.tenant_id::text as tenant_id, w.member_id::text as member_id from wiki_state w
	join ai_settings st on st.tenant_id = w.tenant_id and st.enabled
	join tenants t on t.id = w.tenant_id and t.status = 'active'
	join members m on m.tenant_id = w.tenant_id and m.id = w.member_id and m.status = 'active'
	where (w.running_until is null or w.running_until < now())
	  and (w.requested_at is not null or (w.auto and (w.last_run_at is null or w.last_run_at < now() - sqlc.arg(gap)::text::interval)))
	order by w.requested_at nulls last, w.last_run_at nulls first limit 20;

-- name: WikiRetentionByMember :many
select distinct p.tenant_id::text as tenant_id, p.member_id::text as member_id, coalesce(st.retention_days, 90)::int as days
from (select tenant_id, member_id from wiki_revisions union select tenant_id, member_id from wiki_sources) p
left join ai_settings st on st.tenant_id = p.tenant_id;
