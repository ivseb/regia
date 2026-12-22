-- name: FindVulnReport :one
select id::text from vuln_reports
where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)::text) and digest = sqlc.arg(digest)::text and scanner = sqlc.arg(scanner)::text
  and scanned_at = sqlc.arg(scanned_at)::pg_catalog.timestamptz;

-- name: InsertVulnReport :exec
insert into vuln_reports (tenant_id, id, service_id, version, digest, scanner, scanned_at, counts, total, branch, environment, commit, target)
values (app_tenant(), sqlc.arg(id), sqlc.arg(service_id), sqlc.arg(version), sqlc.arg(digest), sqlc.arg(scanner), sqlc.arg(scanned_at), sqlc.arg(counts),
  sqlc.arg(total), sqlc.arg(branch)::text, sqlc.arg(environment)::text, sqlc.arg(commit)::text, sqlc.arg(target)::text);

-- name: InsertReportFindings :exec
insert into vuln_report_findings (tenant_id, report_id, finding_id)
select app_tenant(), sqlc.arg(report_id), f from unnest(sqlc.arg(finding_ids)::uuid[]) f on conflict do nothing;
