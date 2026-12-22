-- name: UnrankedElements :many
select id::text from elements where space_id = sqlc.arg(space_id) and rank is null and deleted_at is null and not is_draft
order by number;

-- name: RankedElements :many
select id::text from elements where space_id = sqlc.arg(space_id) and deleted_at is null and not is_draft
order by rank collate "C" nulls last, number;

-- name: MaxRank :one
select case when true then (max(rank collate "C")) end as rank
from elements where space_id = sqlc.arg(space_id) and deleted_at is null;

-- name: AssignRanks :exec
update elements e set rank = k.rank from unnest(sqlc.arg(ids)::uuid[], sqlc.arg(ranks)::text[]) as k(id, rank) where e.id = k.id;

-- name: RankOf :one
select rank from elements where id::text = sqlc.arg(id)::text and space_id = sqlc.arg(space_id) and deleted_at is null;

-- name: RankAfter :one
select case when true then (min(rank collate "C")) end as rank
from elements where space_id = sqlc.arg(space_id) and deleted_at is null
and rank collate "C" > sqlc.arg(after_rank)::text and id::text <> sqlc.arg(element_id)::text;

-- name: RankBefore :one
select case when true then (max(rank collate "C")) end as rank
from elements where space_id = sqlc.arg(space_id) and deleted_at is null
and rank collate "C" < sqlc.arg(before_rank)::text and id::text <> sqlc.arg(element_id)::text;

-- name: RankFirstExcept :one
select case when true then (min(rank collate "C")) end as rank
from elements where space_id = sqlc.arg(space_id) and deleted_at is null and id <> sqlc.arg(element_id);

-- name: SetRank :exec
update elements set rank = sqlc.arg(rank)::text where id::text = sqlc.arg(id)::text;

-- name: SetRankInSpace :execrows
update elements set rank = sqlc.arg(rank)::text where id::text = sqlc.arg(id)::text and space_id = sqlc.arg(space_id);

-- name: SetRankByID :exec
update elements set rank = sqlc.arg(rank)::text where id = sqlc.arg(id);
