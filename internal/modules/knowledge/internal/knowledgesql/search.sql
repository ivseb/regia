-- name: Related :many
with q as (select to_tsquery('simple',unaccent(sqlc.arg(query))) as query)
select e.ref::text as key, e.title, ts_headline('simple',left(e.body_text,60000),q.query,sqlc.arg(options)::text) as excerpt, e.updated_at
from elements e join kb_pages k on k.tenant_id=e.tenant_id and k.element_id=e.id cross join q
where e.id in (select * from fts_match_prefix('', sqlc.arg(query), 200,null,null,sqlc.arg(space_ids)::uuid[],null))
and e.space_id=any(sqlc.arg(space_ids)::uuid[]) and e.deleted_at is null and not e.is_draft
and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by ts_rank(e.search,q.query) desc,e.updated_at desc,e.ref limit 12;

-- name: MatchPageIDs :many
select x::text as id from fts_match(sqlc.arg(query)::text, 500, array[sqlc.arg(type_id)::uuid], null, array[sqlc.arg(space_id)::uuid], null) as x
union
select y::text from fts_match_prefix('', sqlc.arg(prefix)::text, 500, array[sqlc.arg(type_id)::uuid], null, array[sqlc.arg(space_id)::uuid], null) as y;

-- name: SearchPages :many
select e.ref::text as key, e.title, coalesce(o.name, '') as state,
       ts_headline('simple', left(e.body_text, 100000), to_tsquery('simple', sqlc.arg(prefix)::text), sqlc.arg(options)::text) as excerpt, e.updated_at
from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id = any(sqlc.arg(ids)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
order by ts_rank(e.search, websearch_to_tsquery('simple', unaccent(sqlc.arg(query)::text)) || to_tsquery('simple', unaccent(sqlc.arg(prefix)::text))) desc, e.updated_at desc
limit sqlc.arg(max_rows);
