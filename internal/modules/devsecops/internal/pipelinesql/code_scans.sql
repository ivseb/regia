-- name: CodeScanUpsert :one
insert into code_scans (tenant_id, service_id, category, scanner, branch, version, commit, fingerprints, scanned_at)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(category), sqlc.arg(scanner), sqlc.arg(branch), sqlc.arg(version), sqlc.arg(commit), sqlc.arg(fingerprints), sqlc.arg(scanned_at))
on conflict (tenant_id, service_id, category, scanner, branch, version) do update set commit = excluded.commit, fingerprints = excluded.fingerprints,
	scanned_at = excluded.scanned_at, received_at = now() where code_scans.scanned_at < excluded.scanned_at
returning id;

-- name: CodeFindingUpsert :exec
insert into findings (tenant_id, fingerprint, source, category, rule_ref, cve, severity, application_element_id, status,
		first_seen, last_seen, service_id, package, layer, url, summary, details, validity)
values (app_tenant(), sqlc.arg(fingerprint), sqlc.arg(source), sqlc.arg(category), sqlc.arg(rule), sqlc.arg(rule), sqlc.arg(severity), sqlc.narg(application_element_id), 'open',
	sqlc.arg(seen_at), sqlc.arg(seen_at), sqlc.arg(service_id), sqlc.arg(package), 'app', sqlc.narg(url), sqlc.narg(summary), sqlc.arg(details), sqlc.narg(validity))
on conflict (tenant_id, fingerprint) do update set severity = excluded.severity, last_seen = greatest(findings.last_seen, excluded.last_seen),
	first_seen = least(findings.first_seen, excluded.first_seen), application_element_id = excluded.application_element_id,
	package = excluded.package, summary = excluded.summary, details = findings.details || excluded.details, url = coalesce(excluded.url, findings.url),
	-- Uno strumento che non controlla la validità non cancella ciò che ha detto un altro.
	validity = coalesce(nullif(excluded.validity, 'unknown'), findings.validity, excluded.validity);

-- name: BranchIsDefault :one
select exists (select 1 from branches where service_id = sqlc.arg(service_id) and ref = sqlc.arg(ref) and is_default);

-- name: CodeScansToRefresh :many
with last_version as (
	select distinct on (category, scanner) id from code_scans where service_id = sqlc.arg(service_id) and version <> '' and branch = '' order by category, scanner, scanned_at desc
)
select cs.branch, coalesce(b.is_default, false)::boolean as is_default, cs.fingerprints from code_scans cs
left join branches b on b.service_id = cs.service_id and b.ref = cs.branch
where cs.service_id = sqlc.arg(service_id) and ((cs.branch <> '' and coalesce(b.state, 'open') in ('open', 'draft')) or cs.id in (select id from last_version));

-- name: CodeFindingsRefresh :exec
update findings f set status = case when f.fingerprint = any(sqlc.arg(open)::text[]) then 'open' else 'fixed' end
where f.service_id = sqlc.arg(service_id) and f.category <> 'vulnerability' and f.status in ('open', 'fixed')
  and (f.status = 'open') is distinct from (f.fingerprint = any(sqlc.arg(open)::text[]));
