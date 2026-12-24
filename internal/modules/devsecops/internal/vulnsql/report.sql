-- name: FindVulnReport :one
select id::text from vuln_reports
where service_id = sqlc.arg(service_id) and lower(version) = lower(sqlc.arg(version)::text) and digest = sqlc.arg(digest)::text and scanner = sqlc.arg(scanner)::text
  and scanned_at = sqlc.arg(scanned_at)::pg_catalog.timestamptz;

-- name: InsertVulnReport :exec
insert into vuln_reports (tenant_id, id, service_id, version, digest, scanner, scanned_at, counts, total, branch, environment, commit, target, imported)
values (app_tenant(), sqlc.arg(id), sqlc.arg(service_id), sqlc.arg(version), sqlc.arg(digest), sqlc.arg(scanner), sqlc.arg(scanned_at), sqlc.arg(counts),
  sqlc.arg(total), sqlc.arg(branch)::text, sqlc.arg(environment)::text, sqlc.arg(commit)::text, sqlc.arg(target)::text, sqlc.arg(imported)::boolean);

-- name: InsertReportFindings :exec
insert into vuln_report_findings (tenant_id, report_id, finding_id)
select app_tenant(), sqlc.arg(report_id), f from unnest(sqlc.arg(finding_ids)::uuid[]) f on conflict do nothing;

-- name: ApplyImportedReport :exec
-- Un foglio importato è il quadro completo della sua fonte, anche se riguarda una versione che non è più quella seguita:
-- ciò che contiene è aperto, ciò che conteneva quello prima e non c'è più è corretto. Un foglio più vecchio non conta.
with this as (
  select r.id, r.service_id, r.scanner from vuln_reports r where r.id = sqlc.arg(id)
    and not exists (select 1 from vuln_reports n where n.tenant_id = r.tenant_id and n.service_id = r.service_id and n.scanner = r.scanner and n.scanned_at > r.scanned_at)
)
update findings f set status = case when l.finding_id is null then 'fixed' else 'open' end
from findings g join this on true left join vuln_report_findings l on l.tenant_id = g.tenant_id and l.report_id = this.id and l.finding_id = g.id
where f.tenant_id = g.tenant_id and f.id = g.id and g.service_id = this.service_id and g.category = 'vulnerability' and g.status in ('open', 'fixed')
  and (g.source = this.scanner or l.finding_id is not null) and (g.status = 'open') is distinct from (l.finding_id is not null);
