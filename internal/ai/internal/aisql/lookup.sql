-- name: MemberDisplayName :one
select display_name from members where id = $1;

-- name: MemberDisplayNameByText :one
select display_name from members where id::text = $1;

-- name: ElementTypeName :one
select name from element_types where key = $1;

-- name: SimilarElements :many
with q as (select case when sqlc.arg(words)::text = '' then null else (websearch_to_tsquery('simple', unaccent(sqlc.arg(words)::text)) || websearch_to_tsquery('italian', unaccent(sqlc.arg(words)::text))) end as ts)
select e.id::text as id, greatest(similarity(e.title, sqlc.arg(title)::text), word_similarity(sqlc.arg(title)::text, e.title),
	case when q.ts is not null and e.search @@ q.ts then 0.15 + ts_rank(e.search, q.ts) else 0 end,
	case when length(e.title) >= 3 and strpos(lower(sqlc.arg(haystack)::text), lower(e.title)) > 0 then 0.6 else 0 end)::float8 as score
from elements e cross join q
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where t.key = any(sqlc.arg(types)::text[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
  and (similarity(e.title, sqlc.arg(title)::text) > 0.2 or word_similarity(sqlc.arg(title)::text, e.title) > 0.4 or (q.ts is not null and e.search @@ q.ts)
       or (length(e.title) >= 3 and strpos(lower(sqlc.arg(haystack)::text), lower(e.title)) > 0))
order by score desc, e.updated_at desc limit sqlc.arg(max_rows);

-- name: ControlRequirements :many
select cr.control_element_id::text as control_id, (f.key || ':' || r.ref)::text as ref, r.title
from control_requirements cr join requirements r on r.id = cr.requirement_id
join framework_versions v on v.id = r.version_id join frameworks f on f.id = v.framework_id
where cr.control_element_id = any(sqlc.arg(ids)::uuid[]) order by f.key, r.ordinal;

-- name: ElementBodies :many
select id::text as id, body_text from elements where id = any(sqlc.arg(ids)::uuid[]);

-- name: FindMembersExact :many
select id::text as id, display_name, coalesce(email, '')::text as email from members
where status = 'active' and (id::text = lower($1) or lower(display_name) = lower($1) or lower(email) = lower($1)) order by display_name limit 6;

-- name: FindMembersLike :many
select id::text as id, display_name, coalesce(email, '')::text as email from members
where status = 'active' and (display_name ilike $1 or email ilike $1) order by display_name limit 6;

-- name: EnumOptions :many
select id::text as id, name from options where option_set_id = $1 and not archived order by ordinal, name;
