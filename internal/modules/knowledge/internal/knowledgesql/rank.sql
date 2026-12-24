-- name: SiblingRank :one
select e.rank from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.space_id = sqlc.arg(space_id)::uuid and e.parent_id is not distinct from sqlc.narg(parent_id)::uuid and e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id <> sqlc.arg(id)::uuid
  and (e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text)));

-- name: RankAfter :one
select rank from elements
where space_id = sqlc.arg(space_id)::uuid and parent_id is not distinct from sqlc.narg(parent_id)::uuid and deleted_at is null and id <> sqlc.arg(id)::uuid
  and rank is not null and (sqlc.arg(from_rank)::text = '' or rank collate "C" > sqlc.arg(from_rank)::text)
order by rank collate "C" asc limit 1;

-- name: RankBefore :one
select rank from elements
where space_id = sqlc.arg(space_id)::uuid and parent_id is not distinct from sqlc.narg(parent_id)::uuid and deleted_at is null and id <> sqlc.arg(id)::uuid
  and rank is not null and (sqlc.arg(from_rank)::text = '' or rank collate "C" < sqlc.arg(from_rank)::text)
order by rank collate "C" desc limit 1;

-- name: LastRank :one
select rank from elements
where space_id = sqlc.arg(space_id)::uuid and parent_id is not distinct from sqlc.narg(parent_id)::uuid and deleted_at is null and id <> sqlc.arg(id)::uuid
  and rank is not null
order by rank collate "C" desc limit 1;

-- name: ApproveCurrentVersion :one
update kb_pages set approved_version = version, reminded_for = null,
	next_review = case when review_months is null then null
	                   else (current_date + make_interval(months => review_months))::date end
where element_id = sqlc.arg(page_id)::uuid returning version;

-- name: StampApprovedVersion :exec
update page_versions set approved_by = sqlc.narg(approved_by)::uuid, approved_at = now()
where element_id = sqlc.arg(page_id)::uuid and version = sqlc.arg(version)::int;
