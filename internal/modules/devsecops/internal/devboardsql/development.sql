-- name: BranchStaleDays :one
select branch_days from devsecops_settings;

-- name: MainRuns :many
-- Gli ultimi controlli del ramo principale di ogni servizio, uno per commit: esecuzioni diverse sullo stesso commit
-- contano insieme, e ne basta una fallita.
select m.service_id::uuid as service_id, r.at::timestamptz as at, r.failed::boolean as failed
from (select unnest(sqlc.arg(services)::uuid[]) as service_id, unnest(sqlc.arg(refs)::text[]) as ref) m
cross join lateral (
  select max(c.at) as at, bool_or(c.verdict = 'failed') as failed
  from (select k.commit, k.at, k.verdict from check_runs k
    where k.service_id = m.service_id and regexp_replace(coalesce(k.ref, ''), '^refs/heads/', '') = m.ref
    order by k.at desc limit 60) c
  group by c.commit order by max(c.at) desc limit sqlc.arg(most)::int
) r
order by 1, 2 desc;
