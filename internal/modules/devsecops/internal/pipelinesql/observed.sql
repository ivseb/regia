-- I servizi con almeno un dato dalla pipeline; quelli di un'applicazione che chi guarda non vede restano fuori.
-- name: ObservedServices :many
select s.id, s.name, s.repository, ae.ref, case when true then ae.title end as title,
	(exists (select 1 from check_runs c where c.service_id = s.id) or exists (select 1 from vuln_reports r where r.service_id = s.id)
	or exists (select 1 from sboms b where b.service_id = s.id) or exists (select 1 from releases rl where rl.service_id = s.id))::boolean as active
from services s
left join (select e.id, e.ref, e.title from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
	where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))) ae on ae.id = s.application_element_id
where s.archived_at is null and (s.application_element_id is null or ae.id is not null) and (sqlc.narg(applications)::uuid[] is null or s.application_element_id = any(sqlc.narg(applications)::uuid[]))
order by ae.title nulls last, s.name;

-- Ultima esecuzione e numero di esecuzioni recenti.
-- name: ObservedLastRuns :many
select distinct on (c.service_id) c.service_id, c.at, c.commit, coalesce(c.ref, '')::text as ref, c.run_id, coalesce(c.url, '')::text as url, c.verdict,
	count(*) filter (where c.at > now() - sqlc.arg(days)::int * interval '1 day') over (partition by c.service_id) as runs
from check_runs c where c.service_id = any(sqlc.arg(services)::uuid[])
order by c.service_id, (c.pull_request is null) desc, c.at desc;

-- I controlli: per nome, l'ultima volta che una pipeline l'ha riportato (fra le 50 esecuzioni più recenti degli ultimi
-- giorni indicati), con l'esecuzione.
-- name: ObservedChecks :many
with recent as (
	select c.service_id, c.at, coalesce(c.ref, '') as ref, c.run_id, coalesce(c.url, '') as url, c.checks,
		row_number() over (partition by c.service_id order by c.at desc) as rn
	from check_runs c where c.service_id = any(sqlc.arg(services)::uuid[]) and c.at > now() - sqlc.arg(days)::int * interval '1 day'
), seen as (
	select r.service_id, r.at, r.ref, r.run_id, r.url, x, lower(btrim(x ->> 'name')) as k
	from recent r, jsonb_array_elements(r.checks) x
	where r.rn <= 50 and coalesce(btrim(x ->> 'name'), '') <> ''
)
select distinct on (service_id, k) service_id::text as service_id, btrim(x ->> 'name')::text as name, coalesce(x ->> 'mode', '')::text as mode, coalesce(x ->> 'outcome', '')::text as outcome,
	coalesce(x ->> 'summary', '')::text as summary, coalesce(x ->> 'url', '')::text as check_url, at, ref::text as ref, run_id::text as run_id, url::text as run_url,
	count(*) over (partition by service_id, k) as runs
from seen
order by service_id, k, at desc;

-- Ultima analisi delle vulnerabilità, con gli scanner degli ultimi giorni indicati.
-- name: ObservedVulnReports :many
select r.service_id, case when true then max(r.scanned_at) end as scanned_at, case when true then (array_agg(r.version order by r.scanned_at desc))[1] end as version,
	case when true then array_to_string(array_agg(distinct r.scanner) filter (where r.scanned_at > now() - sqlc.arg(days)::int * interval '1 day'), ', ') end as scanners
from vuln_reports r where r.service_id = any(sqlc.arg(services)::uuid[]) group by 1;

-- name: ObservedSboms :many
select distinct on (b.service_id) b.service_id, b.received_at, b.version, b.format
from sboms b where b.service_id = any(sqlc.arg(services)::uuid[]) order by b.service_id, b.received_at desc;

-- name: ObservedReleases :many
select distinct on (r.service_id) r.service_id, r.released_at, r.version, coalesce(en.name, '')::text as environment
from releases r left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
where r.service_id = any(sqlc.arg(services)::uuid[]) order by r.service_id, r.released_at desc;
