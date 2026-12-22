-- name: ListActiveClasses :many
select id::text as id, key, name, applies_to, condition, max_days, max_renewals, notice_days, body_kind,
	ratify_in_meeting, source, ordinal, archived from waiver_classes
where not archived order by ordinal, key;

-- name: ListAllClasses :many
select id::text as id, key, name, applies_to, condition, max_days, max_renewals, notice_days, body_kind,
	ratify_in_meeting, source, ordinal, archived from waiver_classes
order by ordinal, key;

-- name: ClassByID :one
select id::text as id, key, name, applies_to, condition, max_days, max_renewals, notice_days, body_kind,
	ratify_in_meeting, source, ordinal, archived from waiver_classes
where id::text = sqlc.arg(id)::text;

-- name: NextClassOrdinal :one
select (coalesce(max(ordinal), 0) + 10)::int as ordinal from waiver_classes;

-- name: ClassKeyExists :one
select exists (select 1 from waiver_classes where key = sqlc.arg(key)::text)::boolean as found;

-- name: InsertClass :exec
insert into waiver_classes (tenant_id, id, key, name, applies_to, condition, max_days, max_renewals, notice_days,
	body_kind, ratify_in_meeting, source, ordinal)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(key)::text, sqlc.arg(name)::text, sqlc.arg(applies_to)::text[], sqlc.arg(condition)::text,
	sqlc.arg(max_days)::int, sqlc.arg(max_renewals)::int, sqlc.arg(notice_days)::int, sqlc.narg(body_kind)::text,
	sqlc.arg(ratify_in_meeting)::boolean, sqlc.arg(source)::text, sqlc.arg(ordinal)::int);

-- name: UpdateClass :exec
update waiver_classes set name = sqlc.arg(name)::text, applies_to = sqlc.arg(applies_to)::text[], condition = sqlc.arg(condition)::text,
	max_days = sqlc.arg(max_days)::int, max_renewals = sqlc.arg(max_renewals)::int, notice_days = sqlc.arg(notice_days)::int,
	body_kind = sqlc.narg(body_kind)::text, ratify_in_meeting = sqlc.arg(ratify_in_meeting)::boolean, source = sqlc.arg(source)::text,
	ordinal = sqlc.arg(ordinal)::int, archived = sqlc.arg(archived)::boolean
where id::text = sqlc.arg(id)::text;

-- name: RatificationDenied :one
select count(*)::bigint as denied from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
where rq.element_id::text = sqlc.arg(element_id)::text and st.ratification_outcome = 'not_ratified';
